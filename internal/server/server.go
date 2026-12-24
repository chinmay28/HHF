// Package server is the HTTP face of the tracker: a JSON API over the
// stored record, and the web client that uses it.
//
// The handlers are thin. Each one reads its request, calls package app (a
// view of the record, or a change run inside store.Update), and writes the
// result as JSON. Errors are {"error": "…"} with a status that says whose
// fault it was: 400 for a request the record refuses, 404 for something
// that is not there, 401 when a password is set and the caller has not
// given it.
//
// These guard a record of someone's finances behind a port:
//
//   - A password, if one is set, checked on every API call. None is set by
//     default; the investor may set one in Settings (package auth).
//   - On a loopback listener, requests must name a loopback host, which
//     stops a web page from reaching the server through a DNS name it
//     points at 127.0.0.1.
//   - On a network listener with no password, requests must name the
//     server by an IP address or by one of its own names, for the same
//     reason: a page elsewhere cannot then read the record through a DNS
//     name of its own.
//   - A request that changes anything must come from the server's own
//     pages: one whose Origin is another site is refused.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/chinmay28/HHF/internal/app"
	"github.com/chinmay28/HHF/internal/auth"
	"github.com/chinmay28/HHF/internal/cpi"
	"github.com/chinmay28/HHF/internal/day"
	"github.com/chinmay28/HHF/internal/dec"
	"github.com/chinmay28/HHF/internal/ledger"
	"github.com/chinmay28/HHF/internal/market"
	"github.com/chinmay28/HHF/internal/paper"
	"github.com/chinmay28/HHF/internal/prices"
	"github.com/chinmay28/HHF/internal/sleeve"
	"github.com/chinmay28/HHF/internal/store"
	"github.com/chinmay28/HHF/internal/strategy"
)

// Config is what a server is made from.
type Config struct {
	// Store is the record to serve. Required.
	Store *store.Store
	// Static is the web client's files, index.html at the root. Nil serves
	// the API alone.
	Static fs.FS
	// Guide is the investor guide PDF, served at /guide.pdf, and Review
	// the fund review, at /fund-review.pdf. Nil serves none.
	Guide  []byte
	Review []byte
	// Auth keeps the password, if there is one: while it requires one, it
	// must be given (POST /api/login) before any other API call is
	// answered. Nil means Password decides.
	Auth *auth.Keeper
	// Password is a fixed password, used when Auth is nil. Empty means none
	// is required and none can be set.
	Password string
	// Fetcher fetches prices on request. Nil turns the feature off.
	Fetcher prices.Source
	// CPI fetches the monthly consumer price index along with prices. Nil
	// leaves CPI to be entered by hand.
	CPI cpi.Source
	// LoopbackOnly says the listener is bound to a loopback address, so
	// requests naming any other host are refused.
	LoopbackOnly bool
	// Hosts, if not nil, are the names this server answers to while no
	// password is required, besides localhost and any IP address. It is
	// not consulted when LoopbackOnly is set or a password is in force.
	// Nil accepts any name.
	Hosts []string
	// Version is reported by /api/health.
	Version string
	// Now is the clock, for tests; time.Now if nil.
	Now func() time.Time
}

// SessionCookie is the name of the cookie a login sets.
const SessionCookie = "hhf_session"

// maxBody bounds any request body: a restore of a long record is the
// largest thing sent.
const maxBody = 32 << 20

// SessionToken is the value of the session cookie for a fixed password: a
// client that chose the password (the Android app) can set the cookie
// itself.
func SessionToken(password string) string { return auth.FixedToken(password) }

type server struct {
	cfg  Config
	auth *auth.Keeper
	mux  *http.ServeMux
	gold gold
}

// New returns the handler for a configuration.
func New(cfg Config) http.Handler {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	s := &server{cfg: cfg, auth: cfg.Auth, mux: http.NewServeMux()}
	if s.auth == nil {
		s.auth = auth.Fixed(cfg.Password)
	}
	s.routes()
	return s.guard(s.mux)
}

func (s *server) routes() {
	m := s.mux
	m.HandleFunc("GET /api/health", s.health)
	m.HandleFunc("GET /api/session", s.session)
	m.HandleFunc("POST /api/password", s.password)
	m.HandleFunc("POST /api/login", s.login)
	m.HandleFunc("POST /api/logout", s.logout)

	m.HandleFunc("GET /api/overview", s.overview)
	m.HandleFunc("GET /api/performance", s.performance)

	m.HandleFunc("GET /api/txns", s.listTxns)
	m.HandleFunc("POST /api/txns", s.addTxns)
	m.HandleFunc("PUT /api/txns/{id}", s.updateTxn)
	m.HandleFunc("DELETE /api/txns/{id}", s.deleteTxn)
	m.HandleFunc("POST /api/txns/import", s.importTxns)
	m.HandleFunc("GET /api/txns/export", s.exportTxns)

	m.HandleFunc("GET /api/prices", s.listPrices)
	m.HandleFunc("PUT /api/prices", s.putPrices)
	m.HandleFunc("DELETE /api/prices/{symbol}/{date}", s.deletePrice)
	m.HandleFunc("POST /api/prices/import", s.importPrices)
	m.HandleFunc("GET /api/prices/export", s.exportPrices)
	m.HandleFunc("POST /api/prices/fetch", s.fetchPrices)

	m.HandleFunc("GET /api/tax", s.tax)
	m.HandleFunc("POST /api/tax/simulate", s.simulate)

	m.HandleFunc("GET /api/strategy", s.strategy)
	m.HandleFunc("POST /api/observations/import", s.importObservations)
	m.HandleFunc("GET /api/observations/export", s.exportObservations)
	m.HandleFunc("GET /api/backtest", s.backtest)
	m.HandleFunc("PUT /api/cpi", s.putCPI)
	m.HandleFunc("POST /api/calc/cpiguided", s.calcCPIGuided)
	m.HandleFunc("POST /api/calc/weeklyratio", s.calcWeeklyRatio)
	m.HandleFunc("POST /api/rebalance", s.rebalance)

	m.HandleFunc("GET /api/settings", s.getSettings)
	m.HandleFunc("PUT /api/settings", s.putSettings)
	m.HandleFunc("GET /api/backup", s.backup)
	m.HandleFunc("POST /api/restore", s.restore)

	m.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		// The path matched no route for this method. If another method
		// would have matched, say so.
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete} {
			probe := r.Clone(r.Context())
			probe.Method = method
			if _, pattern := m.Handler(probe); pattern != "/api/" {
				fail(w, http.StatusMethodNotAllowed, "method not allowed")
				return
			}
		}
		fail(w, http.StatusNotFound, "no such endpoint")
	})
	if s.cfg.Guide != nil {
		m.HandleFunc("GET /guide.pdf", s.guide)
	}
	if s.cfg.Review != nil {
		m.HandleFunc("GET /fund-review.pdf", s.review)
	}
	if s.cfg.Static != nil {
		m.Handle("/", s.static())
	}
}

// open lists the API paths that answer without a session: what the login
// screen itself needs.
var open = map[string]bool{
	"/api/health":  true,
	"/api/session": true,
	"/api/login":   true,
	"/api/logout":  true,
}

func isLoopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// named reports whether a request's Host is one this server answers to
// without a password: localhost, an IP address, or a name in Hosts.
func (s *server) named(hostport string) bool {
	if s.cfg.Hosts == nil {
		return true
	}
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.Trim(host, "[]"), ".")
	if strings.EqualFold(host, "localhost") || net.ParseIP(host) != nil {
		return true
	}
	for _, name := range s.cfg.Hosts {
		if name != "" && strings.EqualFold(host, strings.TrimSuffix(name, ".")) {
			return true
		}
	}
	return false
}

// guard applies the checks described in the package comment before any
// handler runs.
func (s *server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.LoopbackOnly && !isLoopbackHost(r.Host) {
			fail(w, http.StatusForbidden, "this server answers only to localhost")
			return
		}
		required := s.auth.Required()
		if !s.cfg.LoopbackOnly && !required && !s.named(r.Host) {
			fail(w, http.StatusForbidden, "with no password set, this server answers only to its IP address or its own name: open it by IP address, or set a password in Settings")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || !strings.EqualFold(u.Host, r.Host) {
					fail(w, http.StatusForbidden, "requests from another site are refused")
					return
				}
			}
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				fail(w, http.StatusForbidden, "requests from another site are refused")
				return
			}
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
			if required && !open[r.URL.Path] && !s.authed(r) {
				fail(w, http.StatusUnauthorized, "sign in first")
				return
			}
		}
		if r.URL.Path == "/guide.pdf" && required && !s.authed(r) {
			fail(w, http.StatusUnauthorized, "sign in first")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		next.ServeHTTP(w, r)
	})
}

func (s *server) authed(r *http.Request) bool {
	given := ""
	if c, err := r.Cookie(SessionCookie); err == nil {
		given = c.Value
	}
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		given = strings.TrimPrefix(h, "Bearer ")
	}
	return s.auth.Valid(given)
}

// writeJSON sends v with a status.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// failErr picks the status for an error from app or store: not found is
// 404, a body too large 413, and anything else the record refused is 400.
func failErr(w http.ResponseWriter, err error) {
	var tooBig *http.MaxBytesError
	switch {
	case errors.Is(err, app.ErrNotFound):
		fail(w, http.StatusNotFound, "not found")
	case errors.As(err, &tooBig):
		fail(w, http.StatusRequestEntityTooLarge, "that is too large")
	default:
		fail(w, http.StatusBadRequest, err.Error())
	}
}

// readJSON decodes the request body into v, refusing fields v does not
// have: a misspelled field is a mistake to report, not to ignore.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, "that is too large")
		} else {
			fail(w, http.StatusBadRequest, "the request could not be read: "+err.Error())
		}
		return false
	}
	return true
}

// asOf is the date a view is for: the asOf parameter, which the client sets
// to its own local date, or the server's today.
func (s *server) asOf(w http.ResponseWriter, r *http.Request) (day.Day, bool) {
	q := r.URL.Query().Get("asOf")
	if q == "" {
		return day.FromTime(s.cfg.Now()), true
	}
	d, err := day.Parse(q)
	if err != nil {
		fail(w, http.StatusBadRequest, "asOf must be a date like 2027-01-04")
		return 0, false
	}
	return d, true
}

func (s *server) doc() store.Doc {
	var doc store.Doc
	s.cfg.Store.View(func(d store.Doc) { doc = d })
	return doc
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "app": "hhf", "version": s.cfg.Version})
}

func (s *server) session(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"passwordRequired": s.auth.Required(),
		// Whether Settings can set, change or remove the password.
		"passwordManaged": s.auth.Managed(),
		"passwordMin":     auth.MinLength,
		"signedIn":        s.authed(r),
		"canFetch":        s.cfg.Fetcher != nil,
		"priceSources":    s.sources(),
		"hasGuide":        s.cfg.Guide != nil,
		"hasReview":       s.cfg.Review != nil,
		"version":         s.cfg.Version,
	})
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	token, ok := s.auth.Login(req.Password)
	if !ok {
		slow(r)
		fail(w, http.StatusUnauthorized, "that is not the password")
		return
	}
	if token != "" {
		s.setCookie(w, r, token)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"signedIn": true})
}

// slow holds a wrong guess up for a moment, without holding a lock.
func slow(r *http.Request) {
	select {
	case <-time.After(700 * time.Millisecond):
	case <-r.Context().Done():
	}
}

func (s *server) setCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: SessionCookie, Value: token, Path: "/",
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: r.TLS != nil, MaxAge: 180 * 24 * 3600,
	})
}

func clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "", Path: "/", HttpOnly: true, MaxAge: -1})
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	clearCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"signedIn": false})
}

// password sets, changes or removes the password: {"password": "…"} sets
// one, and an empty one removes it. While a password is in force the
// caller is already signed in (the guard saw to that) and must also give
// it as "current", so an unattended signed-in browser is not enough to
// change it. The caller stays signed in; every other session ends.
func (s *server) password(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if !s.auth.Managed() {
		fail(w, http.StatusConflict, auth.ErrFixed.Error())
		return
	}
	if s.auth.Required() {
		if _, ok := s.auth.Login(req.Current); !ok {
			slow(r)
			fail(w, http.StatusForbidden, "that is not the current password")
			return
		}
	}
	if req.Password == "" {
		if err := s.auth.Clear(); err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		clearCookie(w)
		writeJSON(w, http.StatusOK, map[string]bool{"passwordRequired": false})
		return
	}
	token, err := s.auth.Set(req.Password)
	switch {
	case errors.Is(err, auth.ErrTooShort):
		fail(w, http.StatusBadRequest, err.Error())
		return
	case err != nil:
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.setCookie(w, r, token)
	writeJSON(w, http.StatusOK, map[string]bool{"passwordRequired": true})
}

func (s *server) overview(w http.ResponseWriter, r *http.Request) {
	asOf, ok := s.asOf(w, r)
	if !ok {
		return
	}
	o, err := app.BuildOverview(s.doc(), asOf)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *server) performance(w http.ResponseWriter, r *http.Request) {
	asOf, ok := s.asOf(w, r)
	if !ok {
		return
	}
	p, err := app.BuildPerformance(s.doc(), asOf)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *server) listTxns(w http.ResponseWriter, r *http.Request) {
	doc := s.doc()
	d, err := app.Derive(doc)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"txns":  ledger.Sorted(doc.Txns),
		"lots":  d.Book.Lots,
		"sales": d.Book.Sales,
		"cash":  d.Book.Cash,
		"kinds": ledger.Kinds, "methods": ledger.Methods, "funds": strategy.TradingFunds,
	})
}

func (s *server) addTxns(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Txns []ledger.Txn `json:"txns"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if len(req.Txns) == 0 {
		fail(w, http.StatusBadRequest, "no transactions were sent")
		return
	}
	var added []ledger.Txn
	err := s.cfg.Store.Update(func(d *store.Doc) (err error) {
		added, err = app.AddTxns(d, req.Txns...)
		return err
	})
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"txns": added})
}

func (s *server) updateTxn(w http.ResponseWriter, r *http.Request) {
	var t ledger.Txn
	if !readJSON(w, r, &t) {
		return
	}
	var saved ledger.Txn
	err := s.cfg.Store.Update(func(d *store.Doc) (err error) {
		saved, err = app.UpdateTxn(d, r.PathValue("id"), t)
		return err
	})
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *server) deleteTxn(w http.ResponseWriter, r *http.Request) {
	err := s.cfg.Store.Update(func(d *store.Doc) error { return app.DeleteTxn(d, r.PathValue("id")) })
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *server) importTxns(w http.ResponseWriter, r *http.Request) {
	txns, err := app.ParseTxnCSV(r.Body)
	if err != nil {
		failErr(w, err)
		return
	}
	err = s.cfg.Store.Update(func(d *store.Doc) error {
		_, err := app.AddTxns(d, txns...)
		return err
	})
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int{"added": len(txns)})
}

func download(w http.ResponseWriter, name, contentType string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
}

func (s *server) exportTxns(w http.ResponseWriter, r *http.Request) {
	download(w, "hhf-transactions.csv", "text/csv; charset=utf-8")
	_ = app.WriteTxnCSV(w, s.doc().Txns)
}

func (s *server) listPrices(w http.ResponseWriter, r *http.Request) {
	doc := s.doc()
	writeJSON(w, http.StatusOK, map[string]any{"prices": doc.Prices, "funds": strategy.AllFunds, "cpi": doc.CPI})
}

func (s *server) putPrices(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Bars []struct {
			Symbol string `json:"symbol"`
			prices.Bar
		} `json:"bars"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	changed := 0
	err := s.cfg.Store.Update(func(d *store.Doc) error {
		for _, b := range req.Bars {
			n, err := app.PutPrices(d, b.Symbol, b.Bar)
			if err != nil {
				return err
			}
			changed += n
		}
		return nil
	})
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"changed": changed})
}

func (s *server) deletePrice(w http.ResponseWriter, r *http.Request) {
	date, err := day.Parse(r.PathValue("date"))
	if err != nil {
		fail(w, http.StatusBadRequest, "the date must be like 2027-01-04")
		return
	}
	err = s.cfg.Store.Update(func(d *store.Doc) error { return app.DeletePrice(d, r.PathValue("symbol"), date) })
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *server) importPrices(w http.ResponseWriter, r *http.Request) {
	changed := 0
	body, err := io.ReadAll(r.Body)
	if err != nil {
		failErr(w, err)
		return
	}
	err = s.cfg.Store.Update(func(d *store.Doc) (err error) {
		changed, err = app.ImportPrices(d, strings.NewReader(string(body)), r.URL.Query().Get("symbol"))
		return err
	})
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"changed": changed})
}

func (s *server) exportPrices(w http.ResponseWriter, r *http.Request) {
	download(w, "hhf-prices.csv", "text/csv; charset=utf-8")
	_ = s.doc().Prices.WriteCSV(w)
}

// FetchResult is one symbol's outcome of a price fetch.
type FetchResult struct {
	Symbol  string `json:"symbol"`
	Changed int    `json:"changed"`
	// Source names where the bars came from, when the fetcher can say.
	Source string `json:"source,omitempty"`
	Error  string `json:"error,omitempty"`
}

// attributed is a fetcher that can say which of its sources answered, as
// prices.Chain can.
type attributed interface {
	FetchFrom(ctx context.Context, symbol string, first, last day.Day) ([]prices.Bar, string, error)
}

// sourced is a fetcher that can list what it reads from.
type sourced interface{ Names() []string }

// sources lists where prices are fetched from, in the order asked.
func (s *server) sources() []string {
	switch f := s.cfg.Fetcher.(type) {
	case sourced:
		return f.Names()
	case prices.Named:
		return []string{f.Name()}
	}
	return []string{}
}

// CPIResult is the outcome of looking for new CPI levels during a fetch.
type CPIResult struct {
	// Changed counts the months added.
	Changed int    `json:"changed"`
	Source  string `json:"source"`
	Error   string `json:"error,omitempty"`
}

// cpiWanted is the latest month whose CPI could be published by now: the
// month before this one. (It usually appears about the middle of the
// month; until then asking finds nothing new, which is why the source is
// throttled.)
func cpiWanted(now time.Time) string {
	y, m, _ := day.FromTime(now).Date()
	return day.Of(y, m-1, 1).String()[:7]
}

// refreshCPI fills in CPI months the record lacks, if the latest one that
// could be out is among them. It never replaces a level already on file:
// those may have been checked by hand. It returns nil when nothing was
// asked: no source, nothing missing, or (unless byHand) asked recently.
func (s *server) refreshCPI(ctx context.Context, byHand bool) *CPIResult {
	if s.cfg.CPI == nil {
		return nil
	}
	now := s.cfg.Now()
	if _, have := s.doc().CPI[cpiWanted(now)]; have {
		return nil
	}
	if th, ok := s.cfg.CPI.(*cpi.Throttled); ok && byHand {
		th.Reset()
	}
	res := &CPIResult{Source: s.cfg.CPI.Name()}
	year := now.Year()
	levels, err := s.cfg.CPI.Fetch(ctx, year-2, year)
	if errors.Is(err, cpi.ErrTooSoon) {
		return nil
	}
	if err != nil {
		res.Error = err.Error()
		return res
	}
	err = s.cfg.Store.Update(func(d *store.Doc) error {
		for month, level := range levels {
			if _, have := d.CPI[month]; have {
				continue
			}
			if err := app.SetCPI(d, month, level); err != nil {
				return err
			}
			res.Changed++
		}
		return nil
	})
	if err != nil {
		res.Error = err.Error()
	}
	return res
}

// current reports whether a close is on file for every symbol on a day.
func current(doc store.Doc, symbols []string, d day.Day) bool {
	for _, sym := range symbols {
		if bar, ok := doc.Prices.At(prices.Symbol(sym), d); !ok || bar.Close <= 0 {
			return false
		}
	}
	return true
}

func (s *server) fetchPrices(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Fetcher == nil {
		fail(w, http.StatusNotImplemented, "price fetching is turned off on this server")
		return
	}
	var req struct {
		Symbols []string `json:"symbols"`
		From    day.Day  `json:"from"`
		To      day.Day  `json:"to"`
		// Settled asks only for sessions whose close is final, and for
		// nothing at all if those are already on file. It is how the app
		// keeps itself up to date unattended: a price taken while a
		// session is still trading must not be recorded as its close.
		Settled bool `json:"settled"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.To.IsZero() {
		req.To = day.FromTime(s.cfg.Now())
	}
	if settled := market.Settled(s.cfg.Now()); req.Settled && req.To > settled {
		req.To = settled
	}
	doc := s.doc()
	if req.From.IsZero() {
		// Two weeks back, or from where the models stopped if that is
		// earlier, so that one fetch brings them up to date.
		req.From = req.To.Add(-14)
		if next := app.Models(doc, req.To).Through.Add(1); next < req.From {
			req.From = next
		}
		// And far enough back for the momentum ranking in view, which
		// reads 127 sessions, if any of those closes is missing.
		if first := sleeve.Wanted(doc.Prices, req.To); !first.IsZero() && first < req.From {
			req.From = first
		}
	}
	if req.From > req.To || req.To.Sub(req.From) > 366*25 {
		fail(w, http.StatusBadRequest, "the date range is not usable")
		return
	}
	if len(req.Symbols) == 0 {
		// The reference funds for the models, the trading funds for the
		// account, the momentum candidates, and whatever else it is
		// compared with.
		req.Symbols = append(append([]string{}, strategy.AllFunds...), doc.Settings.Benchmarks...)
	}
	if len(req.Symbols) > 25 {
		fail(w, http.StatusBadRequest, "too many symbols at once")
		return
	}
	// Fetch outside the store's lock, then record what came back in one
	// change. One symbol failing does not lose the others.
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	out := map[string]any{"from": req.From, "to": req.To}
	if c := s.refreshCPI(ctx, !req.Settled); c != nil {
		out["cpi"] = c
	}
	if req.Settled && current(doc, req.Symbols, req.To) {
		out["results"], out["from"], out["current"] = []FetchResult{}, req.To, true
		writeJSON(w, http.StatusOK, out)
		return
	}
	results := make([]FetchResult, 0, len(req.Symbols))
	fetched := map[string][]prices.Bar{}
	for _, sym := range req.Symbols {
		sym = prices.Symbol(sym)
		if sym == "" {
			continue
		}
		res := FetchResult{Symbol: sym}
		var bars []prices.Bar
		var err error
		if f, ok := s.cfg.Fetcher.(attributed); ok {
			bars, res.Source, err = f.FetchFrom(ctx, sym, req.From, req.To)
		} else {
			bars, err = s.cfg.Fetcher.Fetch(ctx, sym, req.From, req.To)
		}
		if err != nil {
			res.Error = err.Error()
		} else {
			fetched[sym] = bars
		}
		results = append(results, res)
	}
	err := s.cfg.Store.Update(func(d *store.Doc) error {
		for i := range results {
			if bars, ok := fetched[results[i].Symbol]; ok {
				results[i].Changed = d.Prices.Upsert(results[i].Symbol, bars...)
			}
		}
		return nil
	})
	if err != nil {
		failErr(w, err)
		return
	}
	out["results"] = results
	writeJSON(w, http.StatusOK, out)
}

func (s *server) tax(w http.ResponseWriter, r *http.Request) {
	asOf, ok := s.asOf(w, r)
	if !ok {
		return
	}
	year := 0
	if q := r.URL.Query().Get("year"); q != "" {
		y, err := strconv.Atoi(q)
		if err != nil || y < 1990 || y > 2200 {
			fail(w, http.StatusBadRequest, "year must be a year")
			return
		}
		year = y
	}
	rep, err := app.BuildTax(s.doc(), asOf, year)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *server) simulate(w http.ResponseWriter, r *http.Request) {
	var sale ledger.Txn
	if !readJSON(w, r, &sale) {
		return
	}
	if sale.Date.IsZero() {
		sale.Date = day.FromTime(s.cfg.Now())
	}
	opts, err := app.SimulateSale(s.doc(), sale)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"options": opts, "method": s.doc().Settings.LotMethod})
}

func (s *server) strategy(w http.ResponseWriter, r *http.Request) {
	asOf, ok := s.asOf(w, r)
	if !ok {
		return
	}
	v, err := app.BuildStrategy(s.doc(), asOf)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// importObservations takes an observation log in the tracker's format.
func (s *server) importObservations(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		failErr(w, err)
		return
	}
	changed := 0
	err = s.cfg.Store.Update(func(d *store.Doc) (err error) {
		changed, err = app.ImportObservations(d, strings.NewReader(string(body)))
		return err
	})
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"changed": changed})
}

func (s *server) exportObservations(w http.ResponseWriter, r *http.Request) {
	asOf, ok := s.asOf(w, r)
	if !ok {
		return
	}
	download(w, "hhf-observations.csv", "text/csv; charset=utf-8")
	_ = app.WriteObservations(w, s.doc(), asOf)
}

// goldRetry is how long a failed attempt to fetch GLD's history stands
// before the next request for the backtest tries again.
const goldRetry = 10 * time.Minute

// gold is the backtest's GLD line, which the guide does not publish month
// by month: it is drawn from fetched history, once, and kept in memory.
type gold struct {
	mu     sync.Mutex
	series *paper.BacktestSeries
	failed string
	tried  time.Time
}

// goldLine returns the GLD line, fetching it if need be, or the reason it
// cannot be drawn. Each price source is asked in turn until one has a
// history that covers the backtest and ends where the guide's does.
func (s *server) goldLine(ctx context.Context) (*paper.BacktestSeries, string) {
	if s.cfg.Fetcher == nil {
		return nil, ""
	}
	g := &s.gold
	g.mu.Lock()
	defer g.mu.Unlock()
	now := s.cfg.Now()
	if g.series != nil || (!g.tried.IsZero() && now.Sub(g.tried) < goldRetry) {
		return g.series, g.failed
	}
	g.tried = now
	b := paper.History()
	end, err := day.Parse(b.Months[len(b.Months)-1] + "-01")
	if err != nil {
		g.failed = err.Error()
		return nil, g.failed
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	sources := []prices.Source{s.cfg.Fetcher}
	if chain, ok := s.cfg.Fetcher.(prices.Chain); ok {
		sources = sources[:0]
		for _, src := range chain {
			sources = append(sources, src)
		}
	}
	var why []string
	for _, src := range sources {
		bars, err := src.Fetch(ctx, paper.GoldSymbol, paper.GoldFrom, end.MonthEnd())
		if err == nil {
			var line paper.BacktestSeries
			if line, err = paper.Gold(b, bars); err == nil {
				g.series, g.failed = &line, ""
				return g.series, ""
			}
		}
		why = append(why, err.Error())
	}
	g.failed = strings.Join(why, "; ")
	return nil, g.failed
}

// Backtest is the guide's simulated history with the GLD line added when a
// price source could supply it, and otherwise the reason it is missing.
type Backtest struct {
	paper.Backtest
	GoldMissing string `json:"goldMissing,omitempty"`
}

func (s *server) backtest(w http.ResponseWriter, r *http.Request) {
	out := Backtest{Backtest: paper.History()}
	line, why := s.goldLine(r.Context())
	if line != nil {
		out.Backtest = out.Backtest.With(*line)
	}
	out.GoldMissing = why
	if line != nil || s.cfg.Fetcher == nil {
		// Nothing more can arrive, so the answer may be kept for a day.
		w.Header().Set("Cache-Control", "private, max-age=86400")
	} else {
		w.Header().Set("Cache-Control", "no-store")
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) putCPI(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Month string  `json:"month"`
		Level float64 `json:"level"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if err := s.cfg.Store.Update(func(doc *store.Doc) error { return app.SetCPI(doc, req.Month, req.Level) }); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cpi": s.doc().CPI})
}

func (s *server) calcCPIGuided(w http.ResponseWriter, r *http.Request) {
	var in strategy.CPIGuidedInputs
	if !readJSON(w, r, &in) {
		return
	}
	if !(in.Ratio > 0) || !(in.Mean > 0) || in.Prior < 0 || in.Inflation != in.Inflation {
		fail(w, http.StatusBadRequest, "the ratio and its mean must be above zero")
		return
	}
	if in.Winner == "" {
		in.Winner = s.winner()
	}
	writeJSON(w, http.StatusOK, strategy.CPIGuidedTarget(in))
}

func (s *server) calcWeeklyRatio(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Flags strategy.Flags `json:"flags"`
		// Ratio, if above zero, is this week's closing VTI/GLD ratio, which
		// updates the flags before the allocation is built.
		Ratio        float64 `json:"ratio"`
		StocksWeak   bool    `json:"stocksWeak"`
		BondsQualify bool    `json:"bondsQualify"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	flags := in.Flags
	if in.Ratio > 0 {
		flags = flags.Update(in.Ratio)
	}
	// weights is the model's own target, with the stock funds equal, and
	// invest the investment portfolio's.
	weights := strategy.WeeklyRatioTarget(flags, in.StocksWeak, in.BondsQualify)
	writeJSON(w, http.StatusOK, map[string]any{
		"flags":   flags,
		"weights": weights,
		"invest":  strategy.Invest(weights, s.winner()),
	})
}

// winner is the momentum sleeve's fund today, for the calculators.
func (s *server) winner() string {
	return app.Sleeve(s.doc(), day.FromTime(s.cfg.Now())).Winner()
}

func (s *server) rebalance(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AsOf   day.Day          `json:"asOf"`
		Target *strategy.Ticket `json:"target"`
		// Reserve is cash to leave out; omitted means the setting.
		Reserve *dec.D `json:"reserve"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.AsOf.IsZero() {
		req.AsOf = day.FromTime(s.cfg.Now())
	}
	reserve := dec.D(-1)
	if req.Reserve != nil {
		if *req.Reserve < 0 {
			fail(w, http.StatusBadRequest, "the reserve cannot be negative")
			return
		}
		reserve = *req.Reserve
	}
	v, err := app.BuildRebalance(s.doc(), req.AsOf, req.Target, reserve)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *server) getSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.doc().Settings)
}

func (s *server) putSettings(w http.ResponseWriter, r *http.Request) {
	var in store.Settings
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.cfg.Store.Update(func(doc *store.Doc) error { return app.SetSettings(doc, in) }); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.doc().Settings)
}

func (s *server) backup(w http.ResponseWriter, r *http.Request) {
	b, err := s.cfg.Store.Export()
	if err != nil {
		fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	download(w, "hhf-backup-"+day.FromTime(s.cfg.Now()).String()+".json", "application/json")
	_, _ = w.Write(b)
}

func (s *server) restore(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(r.Body)
	if err != nil {
		failErr(w, err)
		return
	}
	if err := s.cfg.Store.Import(b); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"restored": true})
}

func (s *server) review(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="HHF2026-2027-Fund-Review.pdf"`)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(s.cfg.Review)
}

func (s *server) guide(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="HHF2026-Momentum25-Investor-Guide.pdf"`)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(s.cfg.Guide)
}

// static serves the web client. A path that is not a file is a page of the
// single-page app and gets index.html; the built assets, whose names carry
// a hash of their content, may be cached for good, and everything else is
// checked each time so that a new build is picked up.
func (s *server) static() http.Handler {
	files := http.FileServerFS(s.cfg.Static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			fail(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name == "" {
			name = "index.html"
		}
		if info, err := fs.Stat(s.cfg.Static, name); err != nil || info.IsDir() {
			// Not a file: a client-side route. A missing asset is a 404.
			if strings.HasPrefix(name, "assets/") || strings.Contains(name[strings.LastIndex(name, "/")+1:], ".") {
				http.NotFound(w, r)
				return
			}
			r = r.Clone(r.Context())
			r.URL.Path = "/"
			name = "index.html"
		}
		if strings.HasPrefix(name, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		// Go does not know this extension, and with sniffing turned off a
		// browser is told the app's manifest is plain text.
		if strings.HasSuffix(name, ".webmanifest") {
			w.Header().Set("Content-Type", "application/manifest+json")
		}
		files.ServeHTTP(w, r)
	})
}
