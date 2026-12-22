// Package hostenv adapts the program to a host that lacks what Go expects of
// a Linux machine. The one such host is Android, where there is no
// /etc/resolv.conf: Go's resolver then asks 127.0.0.1:53, nothing answers,
// and no name resolves.
//
// The Android app knows the phone's DNS servers and passes them in HHF_DNS.
// On any other host the variable is unset and nothing here does anything.
package hostenv

import (
	"context"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

// DNSEnv names the environment variable holding DNS server addresses,
// separated by commas: "192.168.1.1,8.8.8.8".
const DNSEnv = "HHF_DNS"

// Servers parses a comma-separated list of DNS server addresses into
// host:port form, dropping anything that is not an IP address.
func Servers(list string) []string {
	var out []string
	for _, s := range strings.Split(list, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		host, port := s, "53"
		if h, p, err := net.SplitHostPort(s); err == nil {
			host, port = h, p
		}
		if net.ParseIP(host) == nil {
			continue
		}
		out = append(out, net.JoinHostPort(host, port))
	}
	return out
}

// Resolver returns a resolver that sends every query to the given servers,
// starting with a different one each time so that a dead server costs one
// timeout and not every lookup.
func Resolver(servers []string) *net.Resolver {
	var next atomic.Uint32
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: 4 * time.Second}
			start := int(next.Add(1))
			var lastErr error
			for i := range servers {
				conn, err := d.DialContext(ctx, network, servers[(start+i)%len(servers)])
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			return nil, lastErr
		},
	}
}

// Apply installs a resolver for the servers named in HHF_DNS as the
// process's default, and reports whether it did.
func Apply() bool {
	servers := Servers(os.Getenv(DNSEnv))
	if len(servers) == 0 {
		return false
	}
	net.DefaultResolver = Resolver(servers)
	return true
}
