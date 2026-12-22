package registry

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFindTheProjectBehindAPackage(t *testing.T) {
	answers := map[string]string{
		"/cargo/ripgrep":               `{"crate":{"description":"ripgrep is a tool\nfor searching","repository":"https://github.com/BurntSushi/ripgrep","homepage":null}}`,
		"/npm/@biomejs%2Fbiome/latest": `{"description":"A toolchain","homepage":"https://biomejs.dev","repository":{"url":"git+https://github.com/biomejs/biome.git"}}`,
		"/npm/old/latest":              `{"repository":"someone/old"}`,
		"/npm/ssh/latest":              `{"repository":{"url":"git@github.com:a/b.git"}}`,
		"/npm/none/latest":             `{"homepage":"https://example.org"}`,
		"/pip/ruff/json":               `{"info":{"summary":"A linter","home_page":"https://docs.astral.sh/ruff","project_urls":{"Changelog":"https://github.com/x/CHANGELOG","Repository":"https://github.com/astral-sh/ruff"}}}`,
		"/pip/plain/json":              `{"info":{"summary":"","home_page":"","project_urls":null}}`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := answers[r.URL.EscapedPath()]
		if !ok {
			http.NotFound(w, r)
		}
		_, _ = io.WriteString(w, body)
	}))
	defer server.Close()
	old := hosts
	defer func() { hosts = old }()
	hosts.cargo, hosts.npm, hosts.pip = server.URL+"/cargo/", server.URL+"/npm/", server.URL+"/pip/"

	for _, c := range []struct{ source, name, line, home string }{
		{"cargo", "ripgrep", "ripgrep is a tool for searching", "https://github.com/BurntSushi/ripgrep"},
		{"bun", "@biomejs/biome", "A toolchain", "https://github.com/biomejs/biome"},
		{"npm", "old", "", "https://github.com/someone/old"},
		{"npm", "ssh", "", "https://github.com/a/b"},
		{"npm", "none", "", "https://example.org"},
		{"uv", "ruff", "A linter", "https://github.com/astral-sh/ruff"},
		{"pip", "plain", "", ""},
		{"pacman", "bat", "", ""},
	} {
		got, err := Find(context.Background(), c.source, c.name)
		if err != nil || got.Line != c.line || got.Home != c.home {
			t.Errorf("%s %s = %+v, %v", c.source, c.name, got, err)
		}
	}
	if _, err := Find(context.Background(), "cargo", "nobody"); err == nil {
		t.Error("a package that is not there has no error")
	}
}
