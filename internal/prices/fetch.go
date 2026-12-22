package prices

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"time"

	"github.com/chinmay28/HHF/internal/day"
)

// Source fetches a fund's daily bars from somewhere. Fetch returns the bars
// for sessions from first through last, oldest first, on the split-adjusted,
// dividend-unadjusted basis the Book expects.
type Source interface {
	Fetch(ctx context.Context, symbol string, first, last day.Day) ([]Bar, error)
}

// Yahoo reads daily history from Yahoo Finance's chart endpoint.
//
// The endpoint is public but undocumented and unsupported: it can change,
// rate-limit or refuse a request without notice, so it is a convenience and
// never the record. The guide's rule stands: verify the closes and
// distributions that decide a trade against the fund's own page.
type Yahoo struct {
	// Client makes the requests; http.DefaultClient if nil.
	Client *http.Client
	// BaseURL is the service's address, for tests; Yahoo's own if empty.
	BaseURL string
}

const yahooBase = "https://query1.finance.yahoo.com"

type yahooChart struct {
	Chart struct {
		Result []struct {
			Meta struct {
				GMTOffset int64 `json:"gmtoffset"`
			} `json:"meta"`
			Timestamp []int64 `json:"timestamp"`
			Events    struct {
				Dividends map[string]struct {
					Amount float64 `json:"amount"`
					Date   int64   `json:"date"`
				} `json:"dividends"`
			} `json:"events"`
			Indicators struct {
				Quote []struct {
					Open  []*float64 `json:"open"`
					Close []*float64 `json:"close"`
				} `json:"quote"`
			} `json:"indicators"`
		} `json:"result"`
		Error *struct {
			Code        string `json:"code"`
			Description string `json:"description"`
		} `json:"error"`
	} `json:"chart"`
}

// Fetch implements Source.
func (y Yahoo) Fetch(ctx context.Context, symbol string, first, last day.Day) ([]Bar, error) {
	symbol = Symbol(symbol)
	if symbol == "" {
		return nil, fmt.Errorf("no symbol")
	}
	if last < first {
		return nil, fmt.Errorf("the range ends before it starts")
	}
	base := y.BaseURL
	if base == "" {
		base = yahooBase
	}
	q := url.Values{}
	q.Set("period1", fmt.Sprint(first.Time().Unix()))
	// The end is exclusive, and bars are stamped at the open: ask through the
	// end of the last day.
	q.Set("period2", fmt.Sprint(last.Add(1).Time().Unix()+86399))
	q.Set("interval", "1d")
	q.Set("events", "div,splits")
	u := fmt.Sprintf("%s/v8/finance/chart/%s?%s", base, url.PathEscape(symbol), q.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	// The service turns away the default Go client string.
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; price-reader)")
	req.Header.Set("Accept", "application/json")
	client := y.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching %s: %w", symbol, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, fmt.Errorf("fetching %s: %w", symbol, err)
	}
	var doc yahooChart
	if err := json.Unmarshal(body, &doc); err != nil {
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("fetching %s: the price service answered %s", symbol, resp.Status)
		}
		return nil, fmt.Errorf("fetching %s: the price service's answer was not understood", symbol)
	}
	if e := doc.Chart.Error; e != nil {
		return nil, fmt.Errorf("fetching %s: %s", symbol, e.Description)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetching %s: the price service answered %s", symbol, resp.Status)
	}
	if len(doc.Chart.Result) == 0 {
		return nil, fmt.Errorf("fetching %s: no data", symbol)
	}
	res := doc.Chart.Result[0]
	// A bar's timestamp is the open, in UTC seconds; the exchange's offset
	// turns it into the exchange's calendar date.
	dateOf := func(ts int64) day.Day { return day.Day((ts + res.Meta.GMTOffset) / 86400) }

	byDate := map[day.Day]*Bar{}
	if len(res.Indicators.Quote) > 0 {
		quote := res.Indicators.Quote[0]
		for i, ts := range res.Timestamp {
			if i >= len(quote.Close) || quote.Close[i] == nil || *quote.Close[i] <= 0 {
				continue // a day the service has no close for
			}
			bar := &Bar{Date: dateOf(ts), Close: *quote.Close[i]}
			if i < len(quote.Open) && quote.Open[i] != nil {
				bar.Open = *quote.Open[i]
			}
			byDate[bar.Date] = bar
		}
	}
	for _, dv := range res.Events.Dividends {
		d := dateOf(dv.Date)
		if bar := byDate[d]; bar != nil {
			bar.Dividend += dv.Amount
		} else {
			byDate[d] = &Bar{Date: d, Dividend: dv.Amount}
		}
	}
	out := make([]Bar, 0, len(byDate))
	for d, bar := range byDate {
		if d >= first && d <= last {
			out = append(out, *bar)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out, nil
}
