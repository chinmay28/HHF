package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func env(pairs ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i < len(pairs); i += 2 {
		m[pairs[i]] = pairs[i+1]
	}
	return func(k string) string { return m[k] }
}

func TestParseServe(t *testing.T) {
	o, err := parseServe(nil, env("HHF_DATA", "/tmp/x.json"))
	if err != nil {
		t.Fatal(err)
	}
	if o.Host != "127.0.0.1" || o.Port != 8127 || o.Data != "/tmp/x.json" || o.Password != "" || o.NoFetch || !o.Loopback() {
		t.Errorf("defaults = %+v", o)
	}
	// The environment sets, a flag overrides.
	o, err = parseServe([]string{"--port", "9000", "--no-fetch"}, env("HHF_PORT", "8500", "HHF_HOST", "localhost", "HHF_DATA", "d.json"))
	if err != nil || o.Port != 9000 || o.Host != "localhost" || !o.NoFetch || !o.Loopback() {
		t.Errorf("options = %+v, err %v", o, err)
	}
	if o, _ := parseServe(nil, env("HHF_NO_FETCH", "1", "HHF_DATA", "d.json")); !o.NoFetch {
		t.Error("HHF_NO_FETCH=1 was not honored")
	}
	// With no data file named, it goes in the user's config directory.
	if o, err := parseServe(nil, env()); err != nil || filepath.Base(o.Data) != "hhf.json" || !filepath.IsAbs(o.Data) {
		t.Errorf("default data = %q, err %v", o.Data, err)
	}

	// Anything but loopback needs a password.
	if _, err := parseServe([]string{"--host", "0.0.0.0"}, env("HHF_DATA", "d.json")); err == nil || !strings.Contains(err.Error(), "password") {
		t.Errorf("an open listener with no password: %v", err)
	}
	o, err = parseServe([]string{"--host", "0.0.0.0"}, env("HHF_DATA", "d.json", "HHF_PASSWORD", "s3cret"))
	if err != nil || o.Password != "s3cret" || o.Loopback() {
		t.Errorf("options = %+v, err %v", o, err)
	}
	// A password file wins over the variable and loses its newline.
	pf := filepath.Join(t.TempDir(), "pw")
	if err := os.WriteFile(pf, []byte("from file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	o, err = parseServe([]string{"--password-file", pf}, env("HHF_DATA", "d.json", "HHF_PASSWORD", "from env"))
	if err != nil || o.Password != "from file" {
		t.Errorf("password = %q, err %v", o.Password, err)
	}

	for name, args := range map[string][]string{
		"bad port":         {"--port", "http"},
		"port too large":   {"--port", "70000"},
		"stray argument":   {"extra"},
		"unknown flag":     {"--verbose"},
		"no password file": {"--password-file", filepath.Join(t.TempDir(), "missing")},
		"empty host":       {"--host", " "},
	} {
		if _, err := parseServe(args, env("HHF_DATA", "d.json")); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestRun(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"version"}, env(), &out, &errOut); code != 0 || !strings.HasPrefix(out.String(), "hhf ") {
		t.Errorf("version = %d %q", code, out.String())
	}
	if code := run(nil, env(), &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "hhf serve") {
		t.Errorf("no arguments = %d", code)
	}
	errOut.Reset()
	if code := run([]string{"frobnicate"}, env(), &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "unknown command") {
		t.Errorf("unknown command = %d %q", code, errOut.String())
	}
	if code := run([]string{"serve", "--port", "x"}, env(), &out, &errOut); code != 2 {
		t.Errorf("bad flag = %d", code)
	}
}

// lineWriter lets a test wait for the server's first line of output.
type lineWriter struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	first chan string
	once  sync.Once
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	if i := strings.IndexByte(w.buf.String(), '\n'); i >= 0 {
		line := w.buf.String()[:i]
		w.once.Do(func() { w.first <- line })
	}
	return len(p), nil
}

func TestServe(t *testing.T) {
	data := filepath.Join(t.TempDir(), "hhf.json")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := &lineWriter{first: make(chan string, 1)}
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, options{Host: "127.0.0.1", Port: 0, Data: data, Password: "pw", NoFetch: true}, out)
	}()
	var line string
	select {
	case line = <-out.first:
	case err := <-done:
		t.Fatalf("serve returned early: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not start")
	}
	url := line[strings.Index(line, "http://"):]

	get := func(path string) (int, string) {
		res, err := http.Get(url + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	if code, body := get("/api/health"); code != 200 || !strings.Contains(body, `"app":"hhf"`) {
		t.Errorf("health = %d %s", code, body)
	}
	// The password is in force, the web client and the guide are embedded.
	if code, _ := get("/api/overview"); code != http.StatusUnauthorized {
		t.Errorf("overview without a session = %d", code)
	}
	if code, body := get("/"); code != 200 || !strings.Contains(strings.ToLower(body), "<!doctype html>") {
		t.Errorf("index = %d", code)
	}
	if _, err := os.Stat(data); err != nil {
		t.Errorf("the data file was not created: %v", err)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("shutdown: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not stop")
	}
}
