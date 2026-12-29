package desktopcatalog

import (
	"strings"
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

func TestSupportAddressIsBuiltHere(t *testing.T) {
	for _, tc := range []struct{ service, page, want string }{
		{"kofi", "dodo986", "https://ko-fi.com/dodo986"},
		{"kofi", "Some_One-1", "https://ko-fi.com/Some_One-1"},
		{"buymeacoffee", "dodo986", "https://buymeacoffee.com/dodo986"},
		{"kofi", strings.Repeat("a", 50), "https://ko-fi.com/" + strings.Repeat("a", 50)},
		{"kofi", strings.Repeat("a", 51), ""},
		{"kofi", "", ""}, {"kofi", "a", ""}, {"kofi", "-ab", ""}, {"kofi", "_ab", ""},
		{"kofi", "../shop", ""}, {"kofi", "ab/cd", ""}, {"kofi", "ab.cd", ""}, {"kofi", "ab%2fcd", ""}, {"kofi", "ab?x=1", ""},
		{"kofi", "ab#x", ""}, {"kofi", "ab:80", ""}, {"kofi", "ab@evil", ""}, {"kofi", "ab cd", ""}, {"kofi", "ab\\cd", ""},
		{"kofi", "dodo\n", ""}, {"kofi", "\ndodo", ""}, {"kofi", "dodo\x00", ""}, {"kofi", "dоdo", ""}, {"kofi", "dodo\u202e", ""},
		{"kofi", "https://evil.example", ""},
		{"kofi", "shop", ""}, {"kofi", "Shop", ""}, {"buymeacoffee", "LOGIN", ""}, {"kofi", "home", ""}, {"kofi", "explore", ""},
		{"Kofi", "dodo986", ""}, {"patreon", "dodo986", ""}, {"", "dodo986", ""}, {"https://evil.example/", "dodo986", ""},
	} {
		if got := supportURL(tc.service, tc.page); got != tc.want {
			t.Errorf("supportURL(%q, %q) = %q, want %q", tc.service, tc.page, got, tc.want)
		}
	}
	for _, page := range supportReserved {
		if supportURL("kofi", page) != "" || supportURL("buymeacoffee", strings.ToUpper(page)) != "" {
			t.Errorf("%q is a page of the service", page)
		}
	}
}

func TestOnlyOriginalSubshellsHaveASupportPage(t *testing.T) {
	entry := func(category, id, origin string, parts bool) Entry {
		e := Entry{Category: category, Release: Release{ID: id, Origin: origin}}
		e.Release.Metadata.ComponentsOnly = parts
		return e
	}
	list := func() []Entry {
		return []Entry{
			entry("subshells", "own", "ryoku-original", false),
			entry("subshells", "port", "upstream", false),
			entry("subshells", "unsaid", "", false),
			entry("subshells", "widgets", "ryoku-original", true),
			entry("rice", "look", "ryoku-original", false),
			entry("bundle", "set", "ryoku-original", false),
			entry("subshells", "broken", "ryoku-original", false),
			entry("subshells", "bad-page", "ryoku-original", false),
			entry("subshells", "none", "ryoku-original", false),
		}
	}
	link := `{"service":"kofi","page":"somebody"}`
	raw := `{"schema":1,"later":true,"subshells":{"own":` + link + `,"port":` + link + `,"unsaid":` + link + `,"widgets":` + link +
		`,"look":` + link + `,"set":` + link + `,"broken":["kofi"],"bad-page":{"service":"kofi","page":"shop","url":"https://evil.example"}}}`
	for _, base := range []string{storeorigin.Base, storeorigin.UnstableBase} {
		for _, e := range applySupport(list(), base, []byte(raw)) {
			want := ""
			if e.Release.ID == "own" {
				want = "https://ko-fi.com/somebody"
			}
			if e.Release.Support != want {
				t.Errorf("%s on %s: %q, want %q", e.Release.ID, base, e.Release.Support, want)
			}
		}
	}
	for name, tc := range map[string]struct{ base, raw string }{
		"another store": {"https://mirror.example", raw},
		"a fork":        {"https://raw.githubusercontent.com/somebody/ryostore/main", raw},
		"a folder":      {"file:///tmp/store", raw},
		"no file":       {storeorigin.Base, ""},
		"not JSON":      {storeorigin.Base, "<html>"},
		"a list":        {storeorigin.Base, `{"schema":1,"subshells":[]}`},
		"a later one":   {storeorigin.Base, strings.Replace(raw, `"schema":1`, `"schema":2`, 1)},
	} {
		for _, e := range applySupport(list(), tc.base, []byte(tc.raw)) {
			if e.Release.Support != "" {
				t.Errorf("%s: %s got %q", name, e.Release.ID, e.Release.Support)
			}
		}
	}
	// a registry cannot say it for itself
	entries, err := Parse([]byte(strings.Replace(string(registry), `"origin": "ryoku-original"`, `"origin": "ryoku-original", "Support": "https://evil.example", "support": "https://evil.example"`, -1)))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Release.Support != "" {
			t.Fatalf("%s brought its own address", e.Release.ID)
		}
	}
}
