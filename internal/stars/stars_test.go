package stars

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestProjectsAreAskedTogetherAndKept(t *testing.T) {
	var searches, singles atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/search/repositories":
			if searches.Add(1) == 1 { // the first time it wants to be left alone
				w.Header().Set("X-RateLimit-Reset", "1")
				w.WriteHeader(http.StatusForbidden)
				return
			}
			var items []string
			for _, q := range strings.Fields(r.URL.Query().Get("q")) {
				if q = strings.TrimPrefix(q, "repo:"); q == "a/one" || q == "b/two" {
					items = append(items, fmt.Sprintf(`{"full_name":%q,"stargazers_count":1234}`, strings.ToUpper(q)))
				}
			}
			fmt.Fprintf(w, `{"items":[%s]}`, strings.Join(items, ","))
		case r.URL.Path == "/repos/old/name":
			singles.Add(1)
			fmt.Fprint(w, `{"full_name":"new/name","stargazers_count":7,"archived":true}`)
		default:
			singles.Add(1)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	file := filepath.Join(t.TempDir(), "x", "stars.json")
	changed := make(chan bool, 8)
	b := Open(file, func() { changed <- true })
	b.api = server.URL
	for range 3 {
		for _, p := range [][2]string{{"A", "One"}, {"b", "two"}, {"old", "name"}, {"no", "where"}, {"bad name", "x&y"}} {
			if _, ok := b.Of(p[0], p[1]); ok {
				t.Fatalf("%v is known before it was asked", p)
			}
		}
	}
	select {
	case <-changed:
	case <-time.After(10 * time.Second):
		t.Fatal("no answer")
	}
	if searches.Load() != 2 || singles.Load() != 2 {
		t.Errorf("%d searches and %d single questions", searches.Load(), singles.Load())
	}
	for _, book := range []*Book{b, Open(file, nil)} {
		one, ok := book.Of("a", "one")
		old, moved := book.Of("old", "name")
		_, lost := book.Of("no", "where")
		if !ok || one.Stars != 1234 || !moved || old.Stars != 7 || !old.Archived || lost {
			t.Errorf("kept %+v %v, %+v %v, %v", one, ok, old, moved, lost)
		}
		if len(book.queue) != 0 {
			t.Errorf("asks again for %v", book.queue)
		}
	}
}

func TestShort(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1k", 1234: "1.2k", 9949: "9.9k", 9950: "10k", 71282: "71k", 999_700: "1M"} {
		if got := Short(n); got != want {
			t.Errorf("%d reads %q, want %q", n, got, want)
		}
	}
}
