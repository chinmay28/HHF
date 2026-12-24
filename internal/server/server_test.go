package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/chinmay28/HHF/internal/auth"
	"github.com/chinmay28/HHF/internal/cpi"
	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/paper"
	"github.com/chinmay28/HHF/internal/prices"
	"github.com/chinmay28/HHF/internal/store"
)

type client struct {
	t      *testing.T
	h      http.Handler
	cookie *http.Cookie
	header map[string]string
	host   string
}

func newClient(t *testing.T, cfg Config) *client {
	t.Helper()
	if cfg.Store == nil {
		st, err := store.Open("")
		if err != nil {
			t.Fatal(err)
		}
		cfg.Store = st
	}
	if cfg.Now == nil {
		cfg.Now = func() time.Time { return time.Date(2027, 1, 8, 12, 0, 0, 0, time.UTC) }
	}
	return &client{t: t, h: New(cfg), header: map[string]string{}}
}

// do makes a request and returns the status and the decoded JSON body (nil
// if the body is not a JSON object).
func (c *client) do(method, path, body string) (int, map[string]any) {
	c.t.Helper()
	status, raw, _ := c.raw(method, path, body)
	var out map[string]any
	_ = json.Unmarshal([]byte(raw), &out)
	return status, out
}

func (c *client) raw(method, path, body string) (int, string, http.Header) {
	c.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if c.host != "" {
		req.Host = c.host
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	for k, v := range c.header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	res := rec.Result()
	for _, ck := range res.Cookies() {
		if ck.Name == SessionCookie {
			c.cookie = ck
		}
	}
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b), res.Header
}

func (c *client) mustOK(method, path, body string) map[string]any {
	c.t.Helper()
	status, out := c.do(method, path, body)
	if status < 200 || status > 299 {
		c.t.Fatalf("%s %s = %d %v", method, path, status, out)
	}
	return out
}

const firstBuys = `{"txns":[
	{"date":"2027-01-04","kind":"deposit","amount":20000},
	{"date":"2027-01-04","kind":"buy","symbol":"vti","shares":25,"price":360},
	{"date":"2027-01-04","kind":"buy","symbol":"QQQM","shares":"15","price":"600"},
	{"date":"2027-01-04","kind":"buy","symbol":"GLDM","shares":3,"price":333},
	{"date":"2027-01-04","kind":"buy","symbol":"BOXX","shares":8,"price":125}
]}`

func TestHealthAndSession(t *testing.T) {
	c := newClient(t, Config{Version: "v1"})
	out := c.mustOK("GET", "/api/health", "")
	if out["ok"] != true || out["version"] != "v1" || out["app"] != "hhf" {
		t.Errorf("health = %v", out)
	}
	out = c.mustOK("GET", "/api/session", "")
	if out["passwordRequired"] != false || out["signedIn"] != true || out["canFetch"] != false {
		t.Errorf("session = %v", out)
	}
	if status, _ := c.do("GET", "/api/nothing", ""); status != http.StatusNotFound {
		t.Errorf("unknown endpoint = %d", status)
	}
	if status, _ := c.do("POST", "/api/overview", ""); status != http.StatusMethodNotAllowed {
		t.Errorf("wrong method = %d", status)
	}
}

func TestPassword(t *testing.T) {
	c := newClient(t, Config{Password: "correct horse", Guide: []byte("%PDF")})
	if status, _ := c.do("GET", "/api/overview", ""); status != http.StatusUnauthorized {
		t.Fatalf("without a session = %d", status)
	}
	if status, _ := c.do("GET", "/guide.pdf", ""); status != http.StatusUnauthorized {
		t.Errorf("the guide without a session = %d", status)
	}
	// The login screen's own calls are open.
	out := c.mustOK("GET", "/api/session", "")
	if out["passwordRequired"] != true || out["signedIn"] != false {
		t.Errorf("session = %v", out)
	}
	c.mustOK("GET", "/api/health", "")

	if status, _ := c.do("POST", "/api/login", `{"password":"wrong"}`); status != http.StatusUnauthorized || c.cookie != nil {
		t.Fatalf("wrong password = %d, cookie %v", status, c.cookie)
	}
	c.mustOK("POST", "/api/login", `{"password":"correct horse"}`)
	if c.cookie == nil || !c.cookie.HttpOnly || c.cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie = %+v", c.cookie)
	}
	c.mustOK("GET", "/api/overview", "")
	if out := c.mustOK("GET", "/api/session", ""); out["signedIn"] != true {
		t.Errorf("session after login = %v", out)
	}

	// The Android app derives the same token from the password it chose.
	c2 := newClient(t, Config{Password: "correct horse"})
	c2.header["Authorization"] = "Bearer " + SessionToken("correct horse")
	c2.mustOK("GET", "/api/overview", "")
	c2.header["Authorization"] = "Bearer " + SessionToken("other")
	if status, _ := c2.do("GET", "/api/overview", ""); status != http.StatusUnauthorized {
		t.Errorf("wrong token = %d", status)
	}

	c.mustOK("POST", "/api/logout", "")
	c.cookie = nil
	if status, _ := c.do("GET", "/api/overview", ""); status != http.StatusUnauthorized {
		t.Errorf("after logout = %d", status)
	}
}

// The password the investor sets in Settings: none to begin with, then set,
// changed and removed, each through the API.
func TestPasswordSetInSettings(t *testing.T) {
	keeper, err := auth.Open(filepath.Join(t.TempDir(), "hhf.auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	keeper.SetCost(10)
	cfg := Config{Auth: keeper}
	c := newClient(t, cfg)
	other := &client{t: t, h: c.h, header: map[string]string{}}

	// Nothing is asked for to begin with.
	if out := c.mustOK("GET", "/api/session", ""); out["passwordRequired"] != false || out["signedIn"] != true || out["passwordManaged"] != true || out["passwordMin"] != float64(auth.MinLength) {
		t.Fatalf("session = %v", out)
	}
	c.mustOK("GET", "/api/overview", "")

	if status, out := c.do("POST", "/api/password", `{"password":"short"}`); status != http.StatusBadRequest || keeper.Required() {
		t.Fatalf("a short password = %d %v", status, out)
	}
	if out := c.mustOK("POST", "/api/password", `{"password":"correct horse"}`); out["passwordRequired"] != true || c.cookie == nil {
		t.Fatalf("set = %v, cookie %v", out, c.cookie)
	}
	// Whoever set it stays signed in; another browser must now sign in.
	c.mustOK("GET", "/api/overview", "")
	if status, _ := other.do("GET", "/api/overview", ""); status != http.StatusUnauthorized {
		t.Fatalf("another browser = %d", status)
	}
	if status, _ := other.do("POST", "/api/password", `{"password":""}`); status != http.StatusUnauthorized {
		t.Fatalf("removing it without a session = %d", status)
	}
	other.mustOK("POST", "/api/login", `{"password":"correct horse"}`)
	other.mustOK("GET", "/api/overview", "")

	// Changing it needs the current one, and ends the other session.
	if status, _ := c.do("POST", "/api/password", `{"current":"wrong","password":"battery staple"}`); status != http.StatusForbidden {
		t.Fatalf("a change with the wrong current password = %d", status)
	}
	if status, _ := c.do("POST", "/api/password", `{"password":"battery staple"}`); status != http.StatusForbidden {
		t.Fatalf("a change with no current password = %d", status)
	}
	c.mustOK("POST", "/api/password", `{"current":"correct horse","password":"battery staple"}`)
	c.mustOK("GET", "/api/overview", "")
	if status, _ := other.do("GET", "/api/overview", ""); status != http.StatusUnauthorized {
		t.Fatalf("the other session after a change = %d", status)
	}
	if status, _ := other.do("POST", "/api/login", `{"password":"correct horse"}`); status != http.StatusUnauthorized {
		t.Fatalf("the old password = %d", status)
	}

	// Removing it needs it too, and opens the server again.
	if status, _ := c.do("POST", "/api/password", `{"current":"correct horse","password":""}`); status != http.StatusForbidden {
		t.Fatalf("removal with the old password = %d", status)
	}
	if out := c.mustOK("POST", "/api/password", `{"current":"battery staple","password":""}`); out["passwordRequired"] != false {
		t.Fatalf("remove = %v", out)
	}
	other.cookie = nil
	other.mustOK("GET", "/api/overview", "")
	if out := other.mustOK("GET", "/api/session", ""); out["passwordRequired"] != false || out["signedIn"] != true {
		t.Fatalf("session after removal = %v", out)
	}

	// A password fixed by the server's configuration cannot be changed here.
	fixed := newClient(t, Config{Password: "correct horse"})
	fixed.mustOK("POST", "/api/login", `{"password":"correct horse"}`)
	if out := fixed.mustOK("GET", "/api/session", ""); out["passwordManaged"] != false {
		t.Errorf("session = %v", out)
	}
	if status, _ := fixed.do("POST", "/api/password", `{"current":"correct horse","password":""}`); status != http.StatusConflict {
		t.Errorf("removing a fixed password = %d", status)
	}
	if status, _ := newClient(t, Config{}).do("POST", "/api/password", `{"password":"correct horse"}`); status != http.StatusConflict {
		t.Errorf("setting one where none can be set = %d", status)
	}
}

// On a network with no password, the server answers to its address and its
// own names only, so a page elsewhere cannot read it through a DNS name
// that it points here.
func TestNamedHosts(t *testing.T) {
	keeper, err := auth.Open(filepath.Join(t.TempDir(), "hhf.auth.json"))
	if err != nil {
		t.Fatal(err)
	}
	keeper.SetCost(10)
	c := newClient(t, Config{Auth: keeper, Hosts: []string{"pi", "pi.local"}})
	for _, host := range []string{"192.168.2.101:8127", "192.168.2.101", "[fd00::1]:8127", "localhost:8127", "pi:8127", "PI.local:8127", "pi.local.:8127"} {
		c.host = host
		c.mustOK("GET", "/api/overview", "")
	}
	for _, host := range []string{"evil.example:8127", "pi.evil.example", "192.168.2.101.evil.example:8127", ""} {
		c.host = host
		if status, _ := c.do("GET", "/api/overview", ""); status != http.StatusForbidden {
			t.Errorf("host %q = %d", host, status)
		}
		if status, _ := c.do("GET", "/", ""); status != http.StatusForbidden {
			t.Errorf("host %q, the page = %d", host, status)
		}
	}
	// With a password in force the name no longer matters: a reverse proxy
	// may give the server any name.
	c.host = "192.168.2.101:8127"
	c.mustOK("POST", "/api/password", `{"password":"correct horse"}`)
	c.host = "hhf.example.com"
	c.mustOK("GET", "/api/overview", "")
}

func TestGuards(t *testing.T) {
	c := newClient(t, Config{LoopbackOnly: true})
	for _, host := range []string{"127.0.0.1:8127", "localhost:8127", "[::1]:8127", "localhost"} {
		c.host = host
		c.mustOK("GET", "/api/health", "")
	}
	// A name that an attacker's DNS points at 127.0.0.1.
	c.host = "evil.example:8127"
	if status, _ := c.do("GET", "/api/health", ""); status != http.StatusForbidden {
		t.Errorf("rebinding host = %d", status)
	}

	// Without the loopback restriction any host is served, but a change
	// must still come from the server's own pages.
	c = newClient(t, Config{})
	c.host = "pi.local:8127"
	c.mustOK("GET", "/api/health", "")
	c.header["Origin"] = "http://pi.local:8127"
	c.mustOK("POST", "/api/txns", firstBuys)
	c.header["Origin"] = "https://evil.example"
	if status, _ := c.do("POST", "/api/txns", firstBuys); status != http.StatusForbidden {
		t.Errorf("cross-origin post = %d", status)
	}
	// Reading is not refused on Origin: the browser's same-origin rule
	// already keeps the answer from another site's script.
	c.mustOK("GET", "/api/overview", "")
	delete(c.header, "Origin")
	c.header["Sec-Fetch-Site"] = "cross-site"
	if status, _ := c.do("DELETE", "/api/txns/x", ""); status != http.StatusForbidden {
		t.Errorf("cross-site delete = %d", status)
	}
}

func TestTransactions(t *testing.T) {
	c := newClient(t, Config{})
	out := c.mustOK("POST", "/api/txns", firstBuys)
	added := out["txns"].([]any)
	if len(added) != 5 {
		t.Fatalf("added = %v", added)
	}
	vti := added[1].(map[string]any)
	id := vti["id"].(string)
	if vti["symbol"] != "VTI" || id == "" {
		t.Errorf("stored = %v", vti)
	}

	out = c.mustOK("GET", "/api/txns", "")
	if len(out["txns"].([]any)) != 5 || len(out["lots"].([]any)) != 4 || out["cash"].(float64) != 1 {
		t.Errorf("list = %v", out)
	}

	// Selling more than is held is refused, and says which and why.
	status, out := c.do("POST", "/api/txns", `{"txns":[{"date":"2027-01-05","kind":"sell","symbol":"VTI","shares":26,"price":361}]}`)
	if status != http.StatusBadRequest || !strings.Contains(out["error"].(string), "only 25 are held") {
		t.Errorf("oversell = %d %v", status, out)
	}
	// So is an edit that would strand a later sale.
	c.mustOK("POST", "/api/txns", `{"txns":[{"date":"2027-01-05","kind":"sell","symbol":"VTI","shares":20,"price":361}]}`)
	status, _ = c.do("PUT", "/api/txns/"+id, `{"date":"2027-01-04","kind":"buy","symbol":"VTI","shares":10,"price":360}`)
	if status != http.StatusBadRequest {
		t.Errorf("edit that breaks a later sale = %d", status)
	}
	status, _ = c.do("DELETE", "/api/txns/"+id, "")
	if status != http.StatusBadRequest {
		t.Errorf("delete that breaks a later sale = %d", status)
	}
	// An edit that keeps the ledger sound goes through.
	edited := c.mustOK("PUT", "/api/txns/"+id, `{"date":"2027-01-04","kind":"buy","symbol":"VTI","shares":25,"price":359.5,"note":"corrected fill"}`)
	if edited["price"].(float64) != 359.5 || edited["id"] != id {
		t.Errorf("edited = %v", edited)
	}

	for name, body := range map[string]string{
		"not json":      `{`,
		"unknown field": `{"txns":[{"date":"2027-01-05","kind":"deposit","amount":5,"colour":"red"}]}`,
		"nothing sent":  `{"txns":[]}`,
		"invalid":       `{"txns":[{"date":"2027-01-05","kind":"buy","symbol":"VTI"}]}`,
		"bad number":    `{"txns":[{"date":"2027-01-05","kind":"deposit","amount":"lots"}]}`,
	} {
		if status, _ := c.do("POST", "/api/txns", body); status != http.StatusBadRequest {
			t.Errorf("%s = %d", name, status)
		}
	}
	if status, _ := c.do("PUT", "/api/txns/nope", `{"date":"2027-01-05","kind":"deposit","amount":5}`); status != http.StatusNotFound {
		t.Errorf("edit of a missing transaction = %d", status)
	}
	if status, _ := c.do("DELETE", "/api/txns/nope", ""); status != http.StatusNotFound {
		t.Errorf("delete of a missing transaction = %d", status)
	}
}

func TestTransactionCSV(t *testing.T) {
	c := newClient(t, Config{})
	out := c.mustOK("POST", "/api/txns/import", "date,kind,symbol,shares,price,amount\n2027-01-04,buy,VTI,10,360,\n3/25/2027,dividend,VTI,,,11.25\n")
	if out["added"].(float64) != 2 {
		t.Errorf("import = %v", out)
	}
	status, body, hdr := c.raw("GET", "/api/txns/export", "")
	if status != 200 || !strings.HasPrefix(hdr.Get("Content-Type"), "text/csv") || !strings.Contains(hdr.Get("Content-Disposition"), "attachment") {
		t.Errorf("export headers = %d %v", status, hdr)
	}
	if !strings.Contains(body, "2027-03-25,dividend,VTI,,,11.25") {
		t.Errorf("export =\n%s", body)
	}
	// A file whose rows would not replay imports nothing.
	status, _ = c.do("POST", "/api/txns/import", "date,kind,symbol,shares,price\n2027-01-05,sell,QQQ,1,600\n2027-01-06,buy,GLD,1,300\n")
	if status != http.StatusBadRequest {
		t.Errorf("unsound import = %d", status)
	}
	if out := c.mustOK("GET", "/api/txns", ""); len(out["txns"].([]any)) != 2 {
		t.Errorf("an unsound import left rows behind: %v", out["txns"])
	}
}

type stubSource struct {
	bars map[string][]prices.Bar
	err  map[string]error
	got  []string
}

func (s *stubSource) Fetch(_ context.Context, symbol string, first, last day.Day) ([]prices.Bar, error) {
	s.got = append(s.got, symbol+" "+first.String()+" "+last.String())
	if err := s.err[symbol]; err != nil {
		return nil, err
	}
	return s.bars[symbol], nil
}

// namedSource is a stubSource that says what it is.
type namedSource struct {
	stubSource
	name string
}

func (s *namedSource) Name() string { return s.name }

func TestPrices(t *testing.T) {
	src := &stubSource{
		bars: map[string][]prices.Bar{"VTI": {{Date: day.MustParse("2027-01-07"), Close: 365}, {Date: day.MustParse("2027-01-08"), Close: 366}}},
		err:  map[string]error{"QQQ": errors.New("rate limited")},
	}
	c := newClient(t, Config{Fetcher: src})

	out := c.mustOK("PUT", "/api/prices", `{"bars":[
		{"symbol":"vti","date":"2026-12-22","close":362,"dividend":1.1246},
		{"symbol":"QQQ","date":"2026-12-21","close":612,"dividend":1.1812}]}`)
	if out["changed"].(float64) != 2 {
		t.Errorf("put = %v", out)
	}
	out = c.mustOK("GET", "/api/prices", "")
	book := out["prices"].(map[string]any)
	if len(book["VTI"].([]any)) != 1 || out["cpi"].(map[string]any)["2026-11"].(float64) != 336.04 {
		t.Errorf("list = %v", out)
	}
	if status, _ := c.do("PUT", "/api/prices", `{"bars":[{"symbol":"VTI","date":"2026-12-22","close":-1}]}`); status != http.StatusBadRequest {
		t.Errorf("negative price = %d", status)
	}

	out = c.mustOK("POST", "/api/prices/import?symbol=gld", "Date,Open,High,Low,Close\n2026-12-18,330,331,329,330.5\n")
	if out["changed"].(float64) != 1 {
		t.Errorf("import = %v", out)
	}
	if status, _ := c.do("POST", "/api/prices/import", "Date,Close\n2026-12-18,330.5\n"); status != http.StatusBadRequest {
		t.Errorf("import with no symbol = %d", status)
	}
	_, csv, _ := c.raw("GET", "/api/prices/export", "")
	if !strings.Contains(csv, "2026-12-18,GLD,330,330.5,") {
		t.Errorf("export =\n%s", csv)
	}

	c.mustOK("DELETE", "/api/prices/GLD/2026-12-18", "")
	if status, _ := c.do("DELETE", "/api/prices/GLD/2026-12-18", ""); status != http.StatusNotFound {
		t.Errorf("second delete = %d", status)
	}
	if status, _ := c.do("DELETE", "/api/prices/GLD/yesterday", ""); status != http.StatusBadRequest {
		t.Errorf("bad date = %d", status)
	}

	// A fetch records what came back and reports what did not.
	out = c.mustOK("POST", "/api/prices/fetch", `{"symbols":["vti","QQQ"],"from":"2027-01-04"}`)
	results := out["results"].([]any)
	vti, qqq := results[0].(map[string]any), results[1].(map[string]any)
	if vti["changed"].(float64) != 2 || vti["error"] != nil {
		t.Errorf("VTI = %v", vti)
	}
	if qqq["changed"].(float64) != 0 || qqq["error"] != "rate limited" {
		t.Errorf("QQQ = %v", qqq)
	}
	// The range defaults to today, which the test clock puts on January 8.
	if src.got[0] != "VTI 2027-01-04 2027-01-08" {
		t.Errorf("fetch asked for %v", src.got)
	}
	// With no symbols it fetches the five funds the models read, the two
	// traded in place of QQQ and GLD and the three other momentum
	// candidates. The models stopped at the December 18 snapshot, but the
	// December 31 ranking reads 127 sessions and none of the candidates'
	// are on file, so the range goes back to the first of them.
	src.got = nil
	c.mustOK("POST", "/api/prices/fetch", `{}`)
	if len(src.got) != 10 || src.got[4] != "BOXX 2026-07-02 2027-01-08" || !strings.HasPrefix(src.got[5], "QQQM ") || !strings.HasPrefix(src.got[6], "GLDM ") ||
		!strings.HasPrefix(src.got[7], "SOXX ") || !strings.HasPrefix(src.got[8], "XLK ") || !strings.HasPrefix(src.got[9], "QUAL ") {
		t.Errorf("default fetch = %v", src.got)
	}
	if status, _ := c.do("POST", "/api/prices/fetch", `{"from":"2027-02-01","to":"2027-01-01"}`); status != http.StatusBadRequest {
		t.Errorf("backwards range = %d", status)
	}

	// An unattended fetch asks only for settled sessions. The test clock
	// reads noon UTC on Friday, January 8: before that day's open in New
	// York, so the last final close is Thursday's, which VTI already has
	// from the fetch above. Nothing is asked.
	src.got = nil
	out = c.mustOK("POST", "/api/prices/fetch", `{"symbols":["VTI"],"settled":true}`)
	if len(src.got) != 0 || out["current"] != true || out["to"] != "2027-01-07" || len(out["results"].([]any)) != 0 {
		t.Errorf("a settled fetch with nothing to do asked for %v, answered %v", src.got, out)
	}
	// A fund without that close is fetched, through Thursday and no later.
	out = c.mustOK("POST", "/api/prices/fetch", `{"symbols":["VTI","GLD"],"settled":true}`)
	if len(src.got) != 2 || !strings.HasSuffix(src.got[0], " 2027-01-07") || out["to"] != "2027-01-07" || out["current"] != nil {
		t.Errorf("settled fetch asked for %v, answered %v", src.got, out)
	}
	// An explicit end before the settled day is honored.
	src.got = nil
	c.mustOK("POST", "/api/prices/fetch", `{"symbols":["GLD"],"settled":true,"to":"2027-01-06"}`)
	if len(src.got) != 1 || !strings.HasSuffix(src.got[0], " 2027-01-06") {
		t.Errorf("settled fetch with an end = %v", src.got)
	}

	// A chain of sources says which one answered, and the session lists
	// them in the order they are asked.
	local := &namedSource{name: "Tickers at 127.0.0.1:8797", stubSource: stubSource{
		bars: map[string][]prices.Bar{"VTI": {{Date: day.MustParse("2027-01-08"), Close: 367}}},
		err:  map[string]error{"GLD": errors.New("has nothing for GLD")},
	}}
	far := &namedSource{name: "Yahoo Finance", stubSource: stubSource{
		bars: map[string][]prices.Bar{"GLD": {{Date: day.MustParse("2027-01-08"), Close: 340}}},
	}}
	ch := newClient(t, Config{Fetcher: prices.Chain{local, far}})
	out = ch.mustOK("POST", "/api/prices/fetch", `{"symbols":["VTI","GLD"],"from":"2027-01-08"}`)
	results = out["results"].([]any)
	if r := results[0].(map[string]any); r["source"] != "Tickers at 127.0.0.1:8797" || r["changed"].(float64) != 1 {
		t.Errorf("VTI = %v", r)
	}
	if r := results[1].(map[string]any); r["source"] != "Yahoo Finance" || r["changed"].(float64) != 1 || r["error"] != nil {
		t.Errorf("GLD = %v", r)
	}
	if len(far.got) != 1 || !strings.HasPrefix(far.got[0], "GLD ") {
		t.Errorf("the second source was asked for %v", far.got)
	}
	if got := ch.mustOK("GET", "/api/session", "")["priceSources"].([]any); len(got) != 2 || got[0] != "Tickers at 127.0.0.1:8797" || got[1] != "Yahoo Finance" {
		t.Errorf("priceSources = %v", got)
	}

	off := newClient(t, Config{})
	if got := off.mustOK("GET", "/api/session", "")["priceSources"].([]any); len(got) != 0 {
		t.Errorf("priceSources when off = %v", got)
	}
	if status, _ := off.do("POST", "/api/prices/fetch", `{}`); status != http.StatusNotImplemented {
		t.Errorf("fetch when off = %d", status)
	}
}

func TestViews(t *testing.T) {
	c := newClient(t, Config{})
	c.mustOK("POST", "/api/txns", firstBuys)
	c.mustOK("PUT", "/api/prices", `{"bars":[
		{"symbol":"VTI","date":"2027-01-04","open":360,"close":361},
		{"symbol":"VTI","date":"2027-01-08","close":370},
		{"symbol":"QQQM","date":"2027-01-08","close":590}]}`)

	o := c.mustOK("GET", "/api/overview", "") // the clock says January 8
	if o["asOf"] != "2027-01-08" || o["value"].(float64) != 20100 || len(o["holdings"].([]any)) != 5 {
		t.Errorf("overview = %v", o)
	}
	o = c.mustOK("GET", "/api/overview?asOf=2027-01-05", "")
	if o["value"].(float64) != 20025 {
		t.Errorf("overview as of January 5 values VTI at the January 4 close: %v", o["value"])
	}
	if status, _ := c.do("GET", "/api/overview?asOf=today", ""); status != http.StatusBadRequest {
		t.Errorf("bad asOf = %d", status)
	}

	p := c.mustOK("GET", "/api/performance", "")
	if len(p["points"].([]any)) != 2 || len(p["curves"].([]any)) == 0 {
		t.Errorf("performance = %v", p)
	}

	tx := c.mustOK("GET", "/api/tax?year=2027", "")
	if len(tx["lots"].([]any)) != 4 || tx["year"].(map[string]any)["year"].(float64) != 2027 {
		t.Errorf("tax = %v", tx)
	}
	if status, _ := c.do("GET", "/api/tax?year=soon", ""); status != http.StatusBadRequest {
		t.Errorf("bad year = %d", status)
	}

	sim := c.mustOK("POST", "/api/tax/simulate", `{"symbol":"VTI","shares":10}`)
	opts := sim["options"].([]any)
	if len(opts) != 4 || opts[0].(map[string]any)["proceeds"].(float64) != 3700 || sim["method"] != "fifo" {
		t.Errorf("simulate = %v", sim)
	}
	if status, _ := c.do("POST", "/api/tax/simulate", `{"symbol":"TLT","shares":1,"price":90}`); status != http.StatusBadRequest {
		t.Errorf("simulate of an unheld fund = %d", status)
	}

	s := c.mustOK("GET", "/api/strategy", "")
	if s["active"].(map[string]any)["model"] != "WeeklyRatio" || s["models"].(map[string]any)["seeded"] != "2026-12-18" || len(s["events"].([]any)) == 0 {
		t.Errorf("strategy = %v", s)
	}
}

func TestStrategyEndpoints(t *testing.T) {
	c := newClient(t, Config{})
	// The clock says January 8, 2027 and nothing is on file: the models
	// stand at the snapshot and say what they are waiting for.
	st := c.mustOK("GET", "/api/strategy", "")
	models := st["models"].(map[string]any)
	if models["through"] != "2026-12-18" || models["halt"].(map[string]any)["date"] != "2026-12-21" || models["next"] != "WeeklyRatio" {
		t.Errorf("models = %v", models)
	}

	// An observation log in the tracker's format brings them forward.
	log, err := os.ReadFile("../paper/testdata/observations-b.csv")
	if err != nil {
		t.Fatal(err)
	}
	out := c.mustOK("POST", "/api/observations/import", string(log))
	if out["changed"].(float64) < 1000 {
		t.Errorf("import = %v", out)
	}
	st = c.mustOK("GET", "/api/strategy?asOf=2027-06-30", "")
	models = st["models"].(map[string]any)
	pending := models["pending"].(map[string]any)
	if models["halt"] != nil || pending["action"] != "switch" || pending["model"] != "CPIGuided" || pending["effective"] != "2027-07-01" {
		t.Errorf("June 30 = halt %v, pending %v", models["halt"], pending)
	}
	if st["active"].(map[string]any)["model"] != "CPIGuided" || len(models["monthEnds"].([]any)) != 8 {
		t.Errorf("active = %v, %d month-ends", st["active"], len(models["monthEnds"].([]any)))
	}
	o := c.mustOK("GET", "/api/overview?asOf=2027-06-30", "")
	if o["models"].(map[string]any)["marks"] != nil {
		t.Error("the overview should not carry the models' history")
	}

	status, csv, hdr := c.raw("GET", "/api/observations/export?asOf=2027-01-08", "")
	if status != 200 || !strings.HasPrefix(csv, "date,VTI_close,") || !strings.Contains(hdr.Get("Content-Disposition"), "hhf-observations.csv") {
		t.Errorf("export = %d %q", status, hdr.Get("Content-Disposition"))
	}
	if lines := strings.Count(csv, "\n"); lines != 14 { // the header and 13 sessions
		t.Errorf("export has %d lines", lines)
	}
	if status, _ := c.do("POST", "/api/observations/import", "date,close\n2026-12-21,1\n"); status != http.StatusBadRequest {
		t.Errorf("a file that is not a log = %d", status)
	}

	bt := c.mustOK("GET", "/api/backtest", "")
	if len(bt["months"].([]any)) != 263 || len(bt["series"].([]any)) != 11 || len(bt["allocations"].(map[string]any)["rows"].([]any)) != 23 || bt["minis"].(map[string]any)["first"] != "2021-01" {
		t.Errorf("backtest = %d months", len(bt["months"].([]any)))
	}

	c = newClient(t, Config{})
	out = c.mustOK("PUT", "/api/cpi", `{"month":"2026-12","level":337.1}`)
	if out["cpi"].(map[string]any)["2026-12"].(float64) != 337.1 {
		t.Errorf("cpi = %v", out)
	}
	if status, _ := c.do("PUT", "/api/cpi", `{"month":"Dec","level":337.1}`); status != http.StatusBadRequest {
		t.Errorf("bad month = %d", status)
	}

	// Page 6's November reading.
	v := c.mustOK("POST", "/api/calc/cpiguided", `{"ratio":1.08710,"mean":0.9193,"inflation":3.737685,"prior":75.904}`)
	if v["changed"] != false || v["adopted"].(float64) != 75.904 || v["target"].(float64) < 71.89 || v["target"].(float64) > 71.90 {
		t.Errorf("CPIGuided = %v", v)
	}
	// The model's own allocation keeps the stock funds equal; the one to
	// invest in puts 70% of the stocks in QQQM, 5% in VTI and 25% in the
	// momentum winner, which on the test clock's January 8 is QUAL, and
	// the gold in GLDM.
	if own, inv := v["weights"].(map[string]any), v["invest"].(map[string]any); own["VTI"].(float64) != 37.952 || inv["QQQM"].(float64) != 53.1328 || inv["VTI"].(float64) != 3.7952 || inv["QUAL"].(float64) != 18.976 || inv["GLDM"] != own["GLD"] || inv["GLD"] != nil || inv["QQQ"] != nil {
		t.Errorf("CPIGuided weights = %v, invest %v", own, inv)
	}
	if status, _ := c.do("POST", "/api/calc/cpiguided", `{"ratio":0,"mean":1}`); status != http.StatusBadRequest {
		t.Errorf("zero ratio = %d", status)
	}
	// Page 9's December 18 target.
	q := c.mustOK("POST", "/api/calc/weeklyratio", `{"flags":[false,false,false,false,false],"ratio":1.09,"stocksWeak":true,"bondsQualify":false}`)
	w := q["weights"].(map[string]any)
	if w["VTI"].(float64) != 45 || w["GLD"].(float64) != 5 || w["BOXX"].(float64) != 5 || w["TLT"].(float64) != 0 {
		t.Errorf("WeeklyRatio = %v", q)
	}
	if inv := q["invest"].(map[string]any); inv["VTI"].(float64) != 4.5 || inv["QQQM"].(float64) != 63 || inv["QUAL"].(float64) != 22.5 || inv["GLDM"].(float64) != 5 || inv["BOXX"].(float64) != 5 {
		t.Errorf("WeeklyRatio to invest = %v", inv)
	}

	// $20,000 of cash into the guide's December 24 target (page 4): 90%
	// stocks, 5% gold and 5% BOXX, with QUAL the winner.
	c.mustOK("POST", "/api/txns", `{"txns":[{"date":"2027-01-04","kind":"deposit","amount":20000}]}`)
	r := c.mustOK("POST", "/api/rebalance", `{"asOf":"2027-01-04"}`)
	lines := r["lines"].([]any)
	if len(lines) != 5 || lines[0].(map[string]any)["delta"].(float64) != 900 || lines[1].(map[string]any)["delta"].(float64) != 12600 || lines[2].(map[string]any)["symbol"] != "QUAL" || lines[2].(map[string]any)["delta"].(float64) != 4500 || lines[3].(map[string]any)["delta"].(float64) != 1000 {
		t.Errorf("rebalance = %v", r)
	}
	r = c.mustOK("POST", "/api/rebalance", `{"asOf":"2027-01-04","reserve":200,"target":{"VTI":24,"QQQM":56,"GLDM":20,"TLT":0,"BOXX":0}}`)
	if r["plan"].(map[string]any)["investable"].(float64) != 19800 || r["problem"] != nil {
		t.Errorf("rebalance with a reserve = %v", r["plan"])
	}
	// A target saved under the reference funds' names is the same target.
	old := c.mustOK("POST", "/api/rebalance", `{"asOf":"2027-01-04","reserve":200,"target":{"VTI":24,"QQQ":56,"GLD":20,"TLT":0,"BOXX":0}}`)
	if old["problem"] != nil || old["target"].(map[string]any)["QQQM"].(float64) != 56 || old["target"].(map[string]any)["GLDM"].(float64) != 20 {
		t.Errorf("a target with the old names = %v", old["target"])
	}
	if status, _ := c.do("POST", "/api/rebalance", `{"reserve":-5}`); status != http.StatusBadRequest {
		t.Errorf("negative reserve = %d", status)
	}
}

func TestSettingsAndBackup(t *testing.T) {
	c := newClient(t, Config{})
	raw := c.mustOK("GET", "/api/settings", "")
	if raw["lotMethod"] != "fifo" || raw["tax"].(map[string]any)["ordinary"].(float64) != 0.37 {
		t.Errorf("settings = %v", raw)
	}
	_, body, _ := c.raw("GET", "/api/settings", "")
	changed := strings.Replace(strings.Replace(body, `"lotMethod":"fifo"`, `"lotMethod":"hifo"`, 1), `"ordinary":0.37`, `"ordinary":0.24`, 1)
	out := c.mustOK("PUT", "/api/settings", changed)
	if out["lotMethod"] != "hifo" || out["tax"].(map[string]any)["ordinary"].(float64) != 0.24 {
		t.Errorf("saved = %v", out)
	}
	bad := strings.Replace(body, `"ordinary":0.37`, `"ordinary":37`, 1)
	if status, _ := c.do("PUT", "/api/settings", bad); status != http.StatusBadRequest {
		t.Errorf("a rate of 37 = %d", status)
	}

	c.mustOK("POST", "/api/txns", firstBuys)
	status, backup, hdr := c.raw("GET", "/api/backup", "")
	if status != 200 || !strings.Contains(hdr.Get("Content-Disposition"), "hhf-backup-2027-01-08.json") {
		t.Fatalf("backup = %d %v", status, hdr)
	}

	other := newClient(t, Config{})
	other.mustOK("POST", "/api/restore", backup)
	if out := other.mustOK("GET", "/api/txns", ""); len(out["txns"].([]any)) != 5 {
		t.Errorf("restored = %v", out["txns"])
	}
	if out := other.mustOK("GET", "/api/settings", ""); out["lotMethod"] != "hifo" {
		t.Errorf("restored settings = %v", out)
	}
	if status, _ := other.do("POST", "/api/restore", `{"txns":[{"id":"x","date":"2027-01-04","kind":"sell","symbol":"VTI","shares":1,"price":1}]}`); status != http.StatusBadRequest {
		t.Errorf("unsound restore = %d", status)
	}
}

func TestStaticAndGuide(t *testing.T) {
	static := fstest.MapFS{
		"index.html":           {Data: []byte("<html>app</html>")},
		"assets/app-abc12.js":  {Data: []byte("console.log(1)")},
		"sw.js":                {Data: []byte("// worker")},
		"manifest.webmanifest": {Data: []byte("{}")},
	}
	c := newClient(t, Config{Static: static, Guide: []byte("%PDF-1.7 guide")})

	status, body, hdr := c.raw("GET", "/", "")
	if status != 200 || body != "<html>app</html>" || hdr.Get("Cache-Control") != "no-cache" {
		t.Errorf("index = %d %q %v", status, body, hdr.Get("Cache-Control"))
	}
	// A page of the single-page app.
	status, body, _ = c.raw("GET", "/tax", "")
	if status != 200 || body != "<html>app</html>" {
		t.Errorf("client route = %d %q", status, body)
	}
	status, body, hdr = c.raw("GET", "/assets/app-abc12.js", "")
	if status != 200 || body != "console.log(1)" || !strings.Contains(hdr.Get("Cache-Control"), "immutable") {
		t.Errorf("asset = %d %v", status, hdr.Get("Cache-Control"))
	}
	if _, _, hdr = c.raw("GET", "/sw.js", ""); hdr.Get("Cache-Control") != "no-cache" {
		t.Errorf("the service worker must be revalidated: %v", hdr.Get("Cache-Control"))
	}
	if _, body, hdr = c.raw("GET", "/manifest.webmanifest", ""); body != "{}" || hdr.Get("Content-Type") != "application/manifest+json" {
		t.Errorf("manifest = %q as %q", body, hdr.Get("Content-Type"))
	}
	for _, missing := range []string{"/assets/gone.js", "/favicon.ico"} {
		if status, _, _ := c.raw("GET", missing, ""); status != http.StatusNotFound {
			t.Errorf("%s = %d", missing, status)
		}
	}
	if status, _, _ := c.raw("POST", "/", ""); status != http.StatusMethodNotAllowed {
		t.Errorf("POST / = %d", status)
	}

	status, body, hdr = c.raw("GET", "/guide.pdf", "")
	if status != 200 || body != "%PDF-1.7 guide" || hdr.Get("Content-Type") != "application/pdf" {
		t.Errorf("guide = %d %v", status, hdr)
	}
	if hdr.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("security headers missing")
	}
}

func TestBodyLimit(t *testing.T) {
	c := newClient(t, Config{})
	big := strings.Repeat("x", maxBody+1)
	if status, _ := c.do("POST", "/api/restore", big); status != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized body = %d", status)
	}
}

type cpiStub struct {
	levels cpi.Levels
	err    error
	asked  []string
}

func (c *cpiStub) Name() string { return "the bureau" }
func (c *cpiStub) Fetch(_ context.Context, first, last int) (cpi.Levels, error) {
	c.asked = append(c.asked, strconv.Itoa(first)+"-"+strconv.Itoa(last))
	return c.levels, c.err
}

// CPI comes along with a price fetch when the latest month that could be
// out is missing, fills gaps only, and is not asked for again and again.
func TestFetchBringsCPI(t *testing.T) {
	src := &stubSource{bars: map[string][]prices.Bar{"VTI": {{Date: day.MustParse("2027-01-07"), Close: 365}}}}
	bureau := &cpiStub{levels: cpi.Levels{"2026-11": 999, "2026-12": 337.5, "2025-12": 324.054}}
	clock := time.Date(2027, 1, 8, 12, 0, 0, 0, time.UTC)
	th := &cpi.Throttled{Source: bureau, Every: 6 * time.Hour, Now: func() time.Time { return clock }}
	c := newClient(t, Config{Fetcher: src, CPI: th, Now: func() time.Time { return clock }})

	// December's level could be out and is not on file: it is asked for.
	out := c.mustOK("POST", "/api/prices/fetch", `{"symbols":["VTI"],"settled":true}`)
	got := out["cpi"].(map[string]any)
	if got["changed"].(float64) != 1 || got["source"] != "the bureau" || got["error"] != nil || len(bureau.asked) != 1 || bureau.asked[0] != "2025-2027" {
		t.Fatalf("cpi = %v, asked %v", got, bureau.asked)
	}
	levels := c.mustOK("GET", "/api/prices", "")["cpi"].(map[string]any)
	// The new month is in; a month already on file is left as it was.
	if levels["2026-12"].(float64) != 337.5 || levels["2026-11"].(float64) != 336.04 {
		t.Errorf("levels = %v", levels)
	}
	// With December on file nothing more is asked, by timer or by hand.
	c.mustOK("POST", "/api/prices/fetch", `{"symbols":["VTI"],"settled":true}`)
	if out := c.mustOK("POST", "/api/prices/fetch", `{"symbols":["VTI"]}`); out["cpi"] != nil || len(bureau.asked) != 1 {
		t.Errorf("asked again: %v, %v", out["cpi"], bureau.asked)
	}

	// Before the release there is nothing new. The timer then asks once
	// per interval, and a fetch by hand asks regardless.
	clock = time.Date(2027, 2, 3, 12, 0, 0, 0, time.UTC)
	if out := c.mustOK("POST", "/api/prices/fetch", `{"symbols":["VTI"],"settled":true}`); out["cpi"].(map[string]any)["changed"].(float64) != 0 || len(bureau.asked) != 2 {
		t.Errorf("before the release: %v, %v", out["cpi"], bureau.asked)
	}
	clock = clock.Add(30 * time.Minute)
	if out := c.mustOK("POST", "/api/prices/fetch", `{"symbols":["VTI"],"settled":true}`); out["cpi"] != nil || len(bureau.asked) != 2 {
		t.Errorf("half an hour later: %v, %v", out["cpi"], bureau.asked)
	}
	bureau.err = errors.New("daily threshold reached")
	if out := c.mustOK("POST", "/api/prices/fetch", `{"symbols":["VTI"]}`); out["cpi"].(map[string]any)["error"] != "daily threshold reached" || len(bureau.asked) != 3 {
		t.Errorf("by hand: %v, %v", out["cpi"], bureau.asked)
	}
	// A CPI failure does not cost the prices.
	if out := c.mustOK("POST", "/api/prices/fetch", `{"symbols":["VTI"],"from":"2027-01-04","to":"2027-01-08"}`); len(out["results"].([]any)) != 1 {
		t.Errorf("results = %v", out)
	}

	// With no CPI source the answer carries no cpi at all.
	if out := newClient(t, Config{Fetcher: src}).mustOK("POST", "/api/prices/fetch", `{"symbols":["VTI"]}`); out["cpi"] != nil {
		t.Errorf("cpi with no source = %v", out["cpi"])
	}
}

// goldHistory is a GLD history that ends where the guide's does.
func goldHistory(scale float64) []prices.Bar {
	b := paper.History()
	bars := []prices.Bar{{Date: day.MustParse("2004-12-31"), Close: 43.80}}
	for i, m := range b.Months {
		c := 43.80 + (43.80*7.5833*scale-43.80)*float64(i+1)/float64(len(b.Months))
		bars = append(bars, prices.Bar{Date: day.MustParse(m + "-01").Add(26), Close: c})
	}
	return bars
}

// The backtest gains a GLD line from the first price source whose history
// fits, fetched once; without one it says why the line is missing.
func TestBacktestGold(t *testing.T) {
	keys := func(out map[string]any) string {
		var k []string
		for _, s := range out["series"].([]any) {
			k = append(k, s.(map[string]any)["key"].(string))
		}
		return strings.Join(k, " ")
	}
	// The first source has only recent days; the second has it all.
	thin := &namedSource{stubSource: stubSource{bars: map[string][]prices.Bar{"GLD": goldHistory(1)[200:]}}, name: "thin"}
	full := &namedSource{stubSource: stubSource{bars: map[string][]prices.Bar{"GLD": goldHistory(1)}}, name: "full"}
	c := newClient(t, Config{Fetcher: prices.Chain{thin, full}})
	out := c.mustOK("GET", "/api/backtest", "")
	if !strings.HasSuffix(keys(out), " gld") || out["goldMissing"] != nil {
		t.Fatalf("series = %s, missing = %v", keys(out), out["goldMissing"])
	}
	if len(thin.got) != 1 || thin.got[0] != "GLD 2004-12-20 2026-11-30" || len(full.got) != 1 {
		t.Errorf("asked thin %v, full %v", thin.got, full.got)
	}
	c.mustOK("GET", "/api/backtest", "")
	if len(full.got) != 1 {
		t.Errorf("fetched again: %v", full.got)
	}

	// A history that is not the guide's is not drawn, and is not asked for
	// again until some minutes have passed.
	clock := time.Date(2027, 1, 8, 12, 0, 0, 0, time.UTC)
	off := &stubSource{bars: map[string][]prices.Bar{"GLD": goldHistory(1.2)}}
	c = newClient(t, Config{Fetcher: off, Now: func() time.Time { return clock }})
	out = c.mustOK("GET", "/api/backtest", "")
	if strings.Contains(keys(out), "gld") || !strings.Contains(out["goldMissing"].(string), "where the guide has") {
		t.Fatalf("series = %s, missing = %v", keys(out), out["goldMissing"])
	}
	c.mustOK("GET", "/api/backtest", "")
	if len(off.got) != 1 {
		t.Errorf("asked again at once: %v", off.got)
	}
	clock = clock.Add(11 * time.Minute)
	off.bars["GLD"] = goldHistory(1)
	if out = c.mustOK("GET", "/api/backtest", ""); !strings.Contains(keys(out), "gld") || len(off.got) != 2 {
		t.Errorf("after the wait: %s, %v", keys(out), off.got)
	}

	// With fetching off there is no line and nothing to explain.
	out = newClient(t, Config{}).mustOK("GET", "/api/backtest", "")
	if strings.Contains(keys(out), "gld") || out["goldMissing"] != nil {
		t.Errorf("no fetcher: %s, %v", keys(out), out["goldMissing"])
	}
}

// Both documents are served, and the session says so.
func TestDocuments(t *testing.T) {
	c := newClient(t, Config{Guide: []byte("%PDF-guide"), Review: []byte("%PDF-review")})
	sess := c.mustOK("GET", "/api/session", "")
	if sess["hasGuide"] != true || sess["hasReview"] != true {
		t.Errorf("session = %v", sess)
	}
	for path, want := range map[string]string{"/guide.pdf": "HHF2026-Momentum25-Investor-Guide.pdf", "/fund-review.pdf": "HHF2026-2027-Fund-Review.pdf"} {
		status, body, hdr := c.raw("GET", path, "")
		if status != 200 || hdr.Get("Content-Type") != "application/pdf" || !strings.Contains(hdr.Get("Content-Disposition"), want) || !strings.HasPrefix(string(body), "%PDF-") {
			t.Errorf("%s: %d %s %q", path, status, hdr.Get("Content-Disposition"), body)
		}
	}
	if sess := newClient(t, Config{}).mustOK("GET", "/api/session", ""); sess["hasReview"] != false {
		t.Errorf("no review, yet hasReview = %v", sess["hasReview"])
	}
}
