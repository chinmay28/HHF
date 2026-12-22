// Command hhf serves the HHF2026 portfolio tracker: a JSON API over one
// data file, and the web client that uses it.
//
//	hhf serve [--host 127.0.0.1] [--port 8127] [--data FILE]
//	          [--password-file FILE] [--no-fetch]
//	hhf version
//
// Each flag has an environment variable (HHF_HOST, HHF_PORT, HHF_DATA,
// HHF_PASSWORD_FILE, HHF_NO_FETCH), and the password itself can be given in
// HHF_PASSWORD. A flag wins over the environment.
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
  --password-file FILE  read the password from FILE
  --no-fetch            do not fetch prices from the internet

A password (HHF_PASSWORD or --password-file) is required to listen on
anything other than this computer's own loopback address.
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
	Password string
	NoFetch  bool
}

// Loopback reports whether the server listens only on this machine.
func (o options) Loopback() bool {
	if o.Host == "localhost" {
		return true
	}
	ip := net.ParseIP(o.Host)
	return ip != nil && ip.IsLoopback()
}

// parseServe settles the options from flags and environment, and refuses a
// combination that would put the record on a network unprotected.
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
	if !o.Loopback() && o.Password == "" {
		return options{}, fmt.Errorf("listening on %s would let anyone who can reach it read and change the record; set a password (HHF_PASSWORD or --password-file), or listen on 127.0.0.1", o.Host)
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
	cfg := server.Config{
		Store:        st,
		Static:       web.FS(),
		Guide:        docs.Guide,
		Password:     o.Password,
		LoopbackOnly: o.Loopback(),
		Version:      version,
	}
	if !o.NoFetch {
		cfg.Fetcher = prices.Yahoo{}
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
