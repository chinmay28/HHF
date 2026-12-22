// Command hhf serves the HHF2026 portfolio tracker: a JSON API over one
// data file, and the web client that uses it.
//
//	hhf serve [--host 127.0.0.1] [--port 8127] [--data FILE]
//	          [--password-file FILE] [--no-fetch]
//	hhf version
//
// Each flag has an environment variable (HHF_HOST, HHF_PORT, HHF_DATA,
// HHF_PASSWORD_FILE, HHF_TICKERS, HHF_NO_FETCH). A flag wins over the
// environment.
//
// Prices are fetched from a Tickers server if one answers at the address
// given (by default this machine's port 8797), and otherwise from Yahoo;
// the monthly CPI comes from the Bureau of Labor Statistics. The app asks
// for both when it opens and every half hour while it stays open.
//
// No password is asked for unless the investor sets one in the app's
// Settings; it is kept beside the data file (package auth). HHF_PASSWORD
// or a password file fixes one from outside instead, as the Android app
// does. HHF_HOSTS names the server for the check package server makes
// while no password is set.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/chinmay28/HHF/docs"
	"github.com/chinmay28/HHF/internal/auth"
	"github.com/chinmay28/HHF/internal/cpi"
	"github.com/chinmay28/HHF/internal/hostenv"
	"github.com/chinmay28/HHF/internal/prices"
	"github.com/chinmay28/HHF/internal/server"
	"github.com/chinmay28/HHF/internal/store"
	"github.com/chinmay28/HHF/internal/web"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

const usage = `hhf tracks a portfolio that follows the HHF2026 strategy.

  hhf serve [flags]   serve the app (default http://127.0.0.1:8127)
  hhf version         print the version

Flags for serve:
  --host ADDR           address to listen on (default 127.0.0.1)
  --port N              port to listen on (default 8127; 0 picks a free one)
  --data FILE           the data file (default: hhf.json in your config directory)
  --password-file FILE  fix the password to the one in FILE
  --tickers URL         a Tickers server to read prices from first
                        (default http://127.0.0.1:8797; "off" for none)
  --no-fetch            do not fetch prices at all

No password is asked for unless you set one, in the app under Settings.
On any address but this computer's own (127.0.0.1), that means anyone who
can reach the port can read and change the record. HHF_PASSWORD or
--password-file fixes a password instead, which Settings then cannot
change. With no password, the server answers to its IP address and its
host name; HHF_HOSTS adds other names, separated by commas.
`

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, "hhf", version)
		return 0
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usage)
		return 0
	case "serve":
		opt, err := parseServe(args[1:], getenv)
		if err != nil {
			if errors.Is(err, flag.ErrHelp) {
				fmt.Fprint(stdout, usage)
				return 0
			}
			fmt.Fprintln(stderr, "hhf:", err)
			return 2
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := serve(ctx, opt, stdout); err != nil {
			fmt.Fprintln(stderr, "hhf:", err)
			return 1
		}
		return 0
	}
	fmt.Fprintf(stderr, "hhf: unknown command %q\n\n%s", args[0], usage)
	return 2
}

// options are what serve runs with, once flags and environment are settled.
type options struct {
	Host     string
	Port     int
	Data     string
	Password string // fixed by the environment or a file; empty if not
	NoFetch  bool
	// Tickers is the address of a Tickers server to read prices from
	// before Yahoo, or empty for none.
	Tickers string
	// Names are what the server answers to, besides IP addresses, while
	// no password is set.
	Names []string
}

// AuthFile is where a password set in Settings is kept: beside the record,
// hhf.json's as hhf.auth.json.
func (o options) AuthFile() string {
	return strings.TrimSuffix(o.Data, filepath.Ext(o.Data)) + ".auth.json"
}

// Loopback reports whether the server listens only on this machine.
func (o options) Loopback() bool {
	if o.Host == "localhost" {
		return true
	}
	ip := net.ParseIP(o.Host)
	return ip != nil && ip.IsLoopback()
}

// parseServe settles the options from flags and environment.
func parseServe(args []string, getenv func(string) string) (options, error) {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	env := func(name, fallback string) string {
		if v := getenv(name); v != "" {
			return v
		}
		return fallback
	}
	host := fs.String("host", env("HHF_HOST", "127.0.0.1"), "")
	port := fs.String("port", env("HHF_PORT", "8127"), "")
	data := fs.String("data", env("HHF_DATA", ""), "")
	passFile := fs.String("password-file", env("HHF_PASSWORD_FILE", ""), "")
	noFetch := fs.Bool("no-fetch", truthy(getenv("HHF_NO_FETCH")), "")
	tickers := fs.String("tickers", env("HHF_TICKERS", prices.TickersDefault), "")
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	if fs.NArg() > 0 {
		return options{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	o := options{Host: strings.TrimSpace(*host), Data: *data, NoFetch: *noFetch, Password: getenv("HHF_PASSWORD")}
	n, err := strconv.Atoi(*port)
	if err != nil || n < 0 || n > 65535 {
		return options{}, fmt.Errorf("the port must be a number from 0 to 65535, not %q", *port)
	}
	o.Port = n
	if *passFile != "" {
		b, err := os.ReadFile(*passFile)
		if err != nil {
			return options{}, fmt.Errorf("reading the password file: %v", err)
		}
		o.Password = strings.TrimRight(string(b), "\r\n")
		if o.Password == "" {
			return options{}, errors.New("the password file is empty")
		}
	}
	if o.Host == "" {
		return options{}, errors.New("the host cannot be empty")
	}
	o.Names = names(getenv("HHF_HOSTS"))
	switch strings.ToLower(strings.TrimSpace(*tickers)) {
	case "off", "none", "no", "0", "false":
	default:
		if o.Tickers, err = prices.ParseTickersURL(*tickers); err != nil {
			return options{}, err
		}
	}
	if o.Data == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return options{}, fmt.Errorf("no place for the data file (%v); name one with --data", err)
		}
		o.Data = filepath.Join(dir, "hhf", "hhf.json")
	}
	return o, nil
}

// sources are where prices are fetched from, in the order asked: a Tickers
// server if one is named, then Yahoo.
func (o options) sources() prices.Chain {
	var c prices.Chain
	if o.Tickers != "" {
		c = append(c, prices.Tickers{BaseURL: o.Tickers})
	}
	return append(c, prices.Yahoo{})
}

// names lists what the server is called: the machine's host name, that
// name on the local network (.local), and any others given.
func names(extra string) []string {
	out := []string{}
	if h, err := os.Hostname(); err == nil && h != "" {
		out = append(out, h)
		if !strings.Contains(h, ".") {
			out = append(out, h+".local")
		}
	}
	for _, n := range strings.Split(extra, ",") {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return out
}

func truthy(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// serve runs the server until the context is cancelled, then lets requests
// in flight finish.
func serve(ctx context.Context, o options, stdout io.Writer) error {
	hostenv.Apply()
	st, err := store.Open(o.Data)
	if err != nil {
		return err
	}
	// A password fixed from outside stands; otherwise it is the investor's
	// to set, or not, in Settings.
	keeper := auth.Fixed(o.Password)
	if o.Password == "" {
		if keeper, err = auth.Open(o.AuthFile()); err != nil {
			return err
		}
	}
	cfg := server.Config{
		Store:        st,
		Static:       web.FS(),
		Guide:        docs.Guide,
		Review:       docs.Review,
		Auth:         keeper,
		LoopbackOnly: o.Loopback(),
		Hosts:        o.Names,
		Version:      version,
	}
	if cfg.Hosts == nil {
		cfg.Hosts = []string{}
	}
	if !o.NoFetch {
		cfg.Fetcher = o.sources()
		// The index comes out once a month and the public service allows
		// few requests a day, so it is asked a few times a day at most.
		cfg.CPI = &cpi.Throttled{Source: cpi.BLS{}, Every: 6 * time.Hour}
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(o.Host, strconv.Itoa(o.Port)))
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           server.New(cfg),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	// The Android app reads this line to learn the port.
	fmt.Fprintf(stdout, "hhf %s listening on http://%s\n", version, ln.Addr())
	fmt.Fprintf(stdout, "data file: %s\n", o.Data)
	if !o.NoFetch {
		fmt.Fprintf(stdout, "prices from: %s\n", strings.Join(o.sources().Names(), ", then "))
	}
	if !o.Loopback() && !keeper.Required() {
		fmt.Fprintln(stdout, "no password is set: anyone who can reach this address can read and change the record. Set one in the app, under Settings.")
	}

	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		return err
	}
	return nil
}
