// Package cpi fetches the consumer price index CPIGuided reads: CPI-U, all
// items, U.S. city average, not seasonally adjusted (the series FRED calls
// CPIAUCNS and the Bureau of Labor Statistics CUUR0000SA0).
//
// The index is published once a month, about the middle of the following
// month, so there is rarely anything new to fetch. Throttled wraps a source
// so that an app polling every half hour asks the publisher a few times a
// day at most: the public service allows an unregistered caller only a
// small number of requests a day.
package cpi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Levels are index levels by month, keyed "2026-11".
type Levels map[string]float64

// Source fetches the monthly levels for a span of calendar years,
// inclusive. Months not yet published are simply absent.
type Source interface {
	Fetch(ctx context.Context, firstYear, lastYear int) (Levels, error)
	Name() string
}

// Series is the BLS series this package reads.
const Series = "CUUR0000SA0"

// BLS reads the Bureau of Labor Statistics' public data API, version 2,
// which needs no key for a single series over a few years.
type BLS struct {
	// Client makes the request; one with a short timeout if nil.
	Client *http.Client
	// BaseURL is the service's address, for tests; the bureau's if empty.
	BaseURL string
}

const blsBase = "https://api.bls.gov"

// Name implements Source.
func (BLS) Name() string { return "the Bureau of Labor Statistics" }

// Fetch implements Source.
func (b BLS) Fetch(ctx context.Context, firstYear, lastYear int) (Levels, error) {
	if firstYear < 1913 || lastYear < firstYear || lastYear-firstYear > 9 {
		return nil, fmt.Errorf("the span of years %d to %d cannot be asked for", firstYear, lastYear)
	}
	base := b.BaseURL
	if base == "" {
		base = blsBase
	}
	u := fmt.Sprintf("%s/publicAPI/v2/timeseries/data/%s?startyear=%d&endyear=%d", base, Series, firstYear, lastYear)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	client := b.Client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching CPI: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("fetching CPI: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetching CPI: the service answered %s", resp.Status)
	}
	return parseBLS(body)
}

// parseBLS reads the API's answer: one series whose data rows carry a
// year, a period ("M01" to "M12"; "M13" is the annual average) and the
// level as text.
func parseBLS(body []byte) (Levels, error) {
	var doc struct {
		Status  string   `json:"status"`
		Message []string `json:"message"`
		Results struct {
			Series []struct {
				SeriesID string `json:"seriesID"`
				Data     []struct {
					Year   string `json:"year"`
					Period string `json:"period"`
					Value  string `json:"value"`
				} `json:"data"`
			} `json:"series"`
		} `json:"Results"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, errors.New("fetching CPI: the answer was not understood")
	}
	if doc.Status != "REQUEST_SUCCEEDED" {
		why := strings.Join(doc.Message, " ")
		if why == "" {
			why = doc.Status
		}
		return nil, fmt.Errorf("fetching CPI: %s", why)
	}
	out := Levels{}
	for _, s := range doc.Results.Series {
		if s.SeriesID != Series {
			continue
		}
		for _, row := range s.Data {
			year, err1 := strconv.Atoi(row.Year)
			month, err2 := strconv.Atoi(strings.TrimPrefix(row.Period, "M"))
			if err1 != nil || err2 != nil || !strings.HasPrefix(row.Period, "M") || month < 1 || month > 12 {
				continue // the annual average, or a period this program does not use
			}
			level, err := strconv.ParseFloat(strings.TrimSpace(row.Value), 64)
			if err != nil || level <= 0 {
				continue // "-" marks a month the bureau did not publish
			}
			out[fmt.Sprintf("%04d-%02d", year, month)] = level
		}
	}
	if len(out) == 0 {
		return nil, errors.New("fetching CPI: the answer held no monthly levels")
	}
	return out, nil
}

// ErrTooSoon is returned by a Throttled source asked again inside its
// interval.
var ErrTooSoon = errors.New("CPI was asked for recently")

// Throttled passes a request on at most once per Every, whether or not it
// succeeded: a publisher that is refusing is not asked harder.
type Throttled struct {
	Source Source
	Every  time.Duration
	// Now is the clock, for tests; time.Now if nil.
	Now func() time.Time

	mu   sync.Mutex
	last time.Time
}

// Name implements Source.
func (t *Throttled) Name() string { return t.Source.Name() }

// Fetch implements Source. It returns ErrTooSoon without asking if the
// last request was less than Every ago.
func (t *Throttled) Fetch(ctx context.Context, firstYear, lastYear int) (Levels, error) {
	now := time.Now
	if t.Now != nil {
		now = t.Now
	}
	t.mu.Lock()
	at := now()
	if !t.last.IsZero() && at.Sub(t.last) < t.Every {
		t.mu.Unlock()
		return nil, ErrTooSoon
	}
	t.last = at
	t.mu.Unlock()
	return t.Source.Fetch(ctx, firstYear, lastYear)
}

// Reset lets the next request through whatever the interval, for a fetch
// the investor asked for by hand.
func (t *Throttled) Reset() {
	t.mu.Lock()
	t.last = time.Time{}
	t.mu.Unlock()
}
