package hostenv

import (
	"strings"
	"testing"
)

func TestServers(t *testing.T) {
	got := Servers(" 192.168.1.1, 8.8.8.8:5353 ,, not-an-ip, 2001:4860:4860::8888 ,[::1]:53")
	want := "192.168.1.1:53|8.8.8.8:5353|[2001:4860:4860::8888]:53|[::1]:53"
	if strings.Join(got, "|") != want {
		t.Errorf("Servers = %v", got)
	}
	if got := Servers(""); len(got) != 0 {
		t.Errorf("empty = %v", got)
	}
}

func TestApply(t *testing.T) {
	t.Setenv(DNSEnv, "")
	if Apply() {
		t.Error("applied with nothing set")
	}
	t.Setenv(DNSEnv, "hostname-only")
	if Apply() {
		t.Error("applied with no usable server")
	}
	if r := Resolver([]string{"127.0.0.1:53"}); r == nil || !r.PreferGo {
		t.Error("the resolver must be Go's own, which is the one that honours Dial")
	}
}
