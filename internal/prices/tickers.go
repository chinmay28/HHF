package prices

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/chinmay28/HHF/internal/day"
)

// Tickers reads daily history from the market-data archive of a Tickers
// server (github.com/chinmay28/tickers), usually one running on the same
// machine or network.
//
// Two of that server's interfaces are used, as its own code documents them:
//
//   - GET /api/archive/symbols/{symbol}/bars?interval=1d&from=…&to=… gives
//     the daily bars: {"bars":[{"t":unix seconds,"o":open,"c":close,…}]}.
//     A daily bar's t is midnight UTC of its date, and prices are
//     split-adjusted and not dividend-adjusted, which is the basis the
//     Book expects.
//   - Its REST API carries no distributions, so those are read through the
//     archive's read-only SQL tool: one JSON-RPC "tools/call" of query_sql
//     POSTed to /mcp, selecting from dividends(symbol, date, amount), which
//     holds per-share amounts by ex-date.
//
// A symbol is answered only if both succeed. Bars without their
// distributions would understate a fund's return and let a model run past
// an ex-date it should have stopped at, so that is an error here, not a
// partial answer.
type Tickers struct {
	// BaseURL is the server's address, such as http://127.0.0.1:8797.
	BaseURL string
	// Client makes the requests; one with a short timeout if nil.
	Client *http.Client
}

// TickersDefault is where a Tickers server listens unless told otherwise.
const TickersDefault = "http://127.0.0.1:8797"

// tickersSymbol is what may be put in a path and, quoted, in a query:
// letters, digits and the few marks that occur in fund and index symbols.
var tickersSymbol = regexp.MustCompile(`^[A-Z0-9.^=-]{1,20}$`)

// ParseTickersURL checks an address given for a Tickers server and returns
// it in the form BaseURL takes: scheme and host, no trailing slash.
func ParseTickersURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("the Tickers address must look like http://127.0.0.1:8797, not %q", raw)
	}
	return u.Scheme + "://" + u.Host + strings.TrimRight(u.Path, "/"), nil
}

// Name implements Named.
func (t Tickers) Name() string {
	if u, err := url.Parse(t.BaseURL); err == nil && u.Host != "" {
		return "Tickers at " + u.Host
	}
	return "Tickers"
}

func (t Tickers) client() *http.Client {
	if t.Client != nil {
		return t.Client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// Fetch implements Source.
func (t Tickers) Fetch(ctx context.Context, symbol string, first, last day.Day) ([]Bar, error) {
	symbol = Symbol(symbol)
	if !tickersSymbol.MatchString(symbol) {
		return nil, fmt.Errorf("%q is not a symbol Tickers can be asked for", symbol)
	}
	if last < first {
		return nil, fmt.Errorf("the range ends before it starts")
	}
	if t.BaseURL == "" {
		return nil, errors.New("no Tickers address")
	}
	byDate := map[day.Day]*Bar{}
	if err := t.bars(ctx, symbol, first, last, byDate); err != nil {
		return nil, fmt.Errorf("fetching %s from %s: %w", symbol, t.Name(), err)
	}
	if err := t.dividends(ctx, symbol, first, last, byDate); err != nil {
		return nil, fmt.Errorf("fetching %s's distributions from %s: %w", symbol, t.Name(), err)
	}
	out := make([]Bar, 0, len(byDate))
	for d, bar := range byDate {
		if d >= first && d <= last {
			out = append(out, *bar)
		}
	}
	if len(out) == 0 {
		// An archive that does not follow the symbol answers with nothing
		// rather than an error; saying so lets a Chain ask elsewhere.
		return nil, fmt.Errorf("%s has nothing for %s from %s to %s", t.Name(), symbol, first, last)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out, nil
}

func (t Tickers) bars(ctx context.Context, symbol string, first, last day.Day, into map[day.Day]*Bar) error {
	q := url.Values{}
	q.Set("interval", "1d")
	q.Set("from", first.String())
	q.Set("to", last.String()) // inclusive
	u := fmt.Sprintf("%s/api/archive/symbols/%s/bars?%s", t.BaseURL, url.PathEscape(symbol), q.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	var doc struct {
		Bars []struct {
			T int64   `json:"t"`
			O float64 `json:"o"`
			C float64 `json:"c"`
			S string  `json:"s"`
		} `json:"bars"`
	}
	if err := t.do(req, &doc); err != nil {
		return err
	}
	for _, b := range doc.Bars {
		if b.C <= 0 || b.S != "" { // no close, or not the regular session
			continue
		}
		d := day.Day(b.T / 86400)
		into[d] = &Bar{Date: d, Open: b.O, Close: b.C}
	}
	return nil
}

func (t Tickers) dividends(ctx context.Context, symbol string, first, last day.Day, into map[day.Day]*Bar) error {
	// The symbol has been checked against tickersSymbol and the dates are
	// formatted here, so nothing a caller typed reaches the statement.
	sql := fmt.Sprintf("SELECT date, amount FROM dividends WHERE symbol = '%s' AND date >= '%s' AND date <= '%s' ORDER BY date",
		symbol, first, last)
	call := map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "query_sql", "arguments": map[string]any{"sql": sql, "maxRows": 10000}},
	}
	body, err := json.Marshal(call)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.BaseURL+"/mcp", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	var rpc struct {
		Result *struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := t.do(req, &rpc); err != nil {
		return err
	}
	switch {
	case rpc.Error != nil:
		return errors.New(rpc.Error.Message)
	case rpc.Result == nil || len(rpc.Result.Content) == 0:
		return errors.New("the answer was empty")
	case rpc.Result.IsError:
		return errors.New(rpc.Result.Content[0].Text)
	}
	var res struct {
		Rows      [][]any `json:"rows"`
		Truncated bool    `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(rpc.Result.Content[0].Text), &res); err != nil {
		return errors.New("the answer was not understood")
	}
	if res.Truncated {
		return errors.New("more distributions than one answer holds; ask for a shorter range")
	}
	for _, row := range res.Rows {
		if len(row) != 2 {
			return errors.New("the answer was not understood")
		}
		text, ok1 := row[0].(string)
		amount, ok2 := row[1].(float64)
		d, err := day.Parse(text)
		if !ok1 || !ok2 || err != nil || amount < 0 {
			return errors.New("the answer was not understood")
		}
		if amount == 0 {
			continue
		}
		if bar := into[d]; bar != nil {
			bar.Dividend += amount
		} else {
			into[d] = &Bar{Date: d, Dividend: amount}
		}
	}
	return nil
}

// do sends a request and decodes a JSON answer, turning the server's own
// {"error": "…"} into the error.
func (t Tickers) do(req *http.Request, into any) error {
	req.Header.Set("Accept", "application/json")
	resp, err := t.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(body, &e) == nil && e.Error != "" {
			return errors.New(e.Error)
		}
		return fmt.Errorf("the server answered %s", resp.Status)
	}
	if err := json.Unmarshal(body, into); err != nil {
		return errors.New("the answer was not understood")
	}
	return nil
}

// Named is a Source that can say what it is, for telling the investor
// where a session's prices came from.
type Named interface {
	Source
	Name() string
}

// Name implements Named.
func (Yahoo) Name() string { return "Yahoo Finance" }

// Chain asks each source in turn and takes the first answer: a local
// Tickers server first, say, and Yahoo if it is not there or does not have
// the symbol.
type Chain []Named

// Names lists the sources in the order they are asked.
func (c Chain) Names() []string {
	out := make([]string, len(c))
	for i, s := range c {
		out[i] = s.Name()
	}
	return out
}

// FetchFrom is Fetch that also names the source that answered. If none
// did, the error says what each one said.
func (c Chain) FetchFrom(ctx context.Context, symbol string, first, last day.Day) ([]Bar, string, error) {
	var errs []error
	for _, s := range c {
		bars, err := s.Fetch(ctx, symbol, first, last)
		if err == nil {
			return bars, s.Name(), nil
		}
		errs = append(errs, err)
		if ctx.Err() != nil {
			break
		}
	}
	if len(errs) == 0 {
		return nil, "", errors.New("no price source is configured")
	}
	return nil, "", errors.Join(errs...)
}

// Fetch implements Source.
func (c Chain) Fetch(ctx context.Context, symbol string, first, last day.Day) ([]Bar, error) {
	bars, _, err := c.FetchFrom(ctx, symbol, first, last)
	return bars, err
}
