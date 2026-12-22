package ui

import (
	"errors"
	"net"
	"net/http"
	"os"
	"testing"
)

// offline keeps the tests to this computer: what a page looks up on the way is
// not theirs to ask, and an answer would change what they see.
type offline struct{ http.RoundTripper }

func (o offline) RoundTrip(r *http.Request) (*http.Response, error) {
	if ip := net.ParseIP(r.URL.Hostname()); ip == nil || !ip.IsLoopback() {
		return nil, errors.New("the tests have no network")
	}
	return o.RoundTripper.RoundTrip(r)
}

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "ryostore-ui-test")
	if err != nil {
		panic(err)
	}
	if os.Getenv("SHOTS") == "" {
		http.DefaultTransport = offline{http.DefaultTransport}
	}
	for k, v := range map[string]string{"RYOSTORE_CONTENT_HELPER": "/bin/false", "XDG_CACHE_HOME": dir} {
		if os.Getenv("SHOTS") == "" {
			os.Setenv(k, v)
		}
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
