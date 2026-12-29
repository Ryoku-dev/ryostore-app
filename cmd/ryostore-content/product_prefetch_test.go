package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// manyFiles is an item of count small files.
func manyFiles(count int) []shellTestFile {
	files := defaultShellFiles()
	for i := len(files); i < count; i++ {
		files = append(files, shellTestFile{path: fmt.Sprintf("qml/part%d/File%d.qml", i%40, i), body: fmt.Sprintf("Item { property int n: %d }\n", i)})
	}
	return files
}

// slowStore serves the fixture catalogue over HTTP. answer sees each request
// for a file of the item first and returns true when it answered it.
type slowStore struct {
	*httptest.Server
	asked   atomic.Int64
	open    atomic.Int64
	most    atomic.Int64
	sockets atomic.Int64
}

func serveSlowly(t *testing.T, f *shellFixture, answer func(http.ResponseWriter, *http.Request) bool) *slowStore {
	t.Helper()
	files := http.FileServer(http.Dir(f.catalogue))
	s := &slowStore{}
	s.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".json") {
			files.ServeHTTP(w, r)
			return
		}
		s.asked.Add(1)
		open := s.open.Add(1)
		defer s.open.Add(-1)
		for most := s.most.Load(); open > most && !s.most.CompareAndSwap(most, open); most = s.most.Load() {
		}
		if !answer(w, r) {
			files.ServeHTTP(w, r)
		}
	}))
	s.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			s.sockets.Add(1)
		}
	}
	s.Start()
	t.Cleanup(s.Close)
	t.Setenv("RYOSTORE_REVAMPED_BASE", s.URL)
	return s
}

func quickBackoff(t *testing.T) {
	t.Helper()
	before := prefetchBackoff
	prefetchBackoff = 5 * time.Millisecond
	t.Cleanup(func() { prefetchBackoff = before })
}

func installExample(ctx context.Context, entry ProductEntry) error {
	return installProduct(ctx, newCatalogCache(), "subshells", entry)
}

// Installing an item of thousands of files asked for them one after another,
// so a small item took minutes. They are fetched at the same time, over
// connections that are kept, and the progress only ever goes forward.
func TestInstallFetchesManyFilesAtOnce(t *testing.T) {
	const count, delay = 2000, 5 * time.Millisecond
	f := newShellFixture(t)
	entry := f.addCatalogueItem("subshells", "example", testShellManifest(), manyFiles(count), nil)
	s := serveSlowly(t, f, func(http.ResponseWriter, *http.Request) bool { time.Sleep(delay); return false })
	var out bytes.Buffer
	reporter := newProgressReporter(&out)
	reporter.interval = 0
	start := time.Now()
	if err := installExample(withProgress(context.Background(), reporter), entry); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > count*delay/2 {
		t.Errorf("%d files took %s, one after another is %s", count, took, count*delay)
	}
	if s.asked.Load() != count {
		t.Errorf("%d requests for %d files", s.asked.Load(), count)
	}
	if most := s.most.Load(); most < 4 || most > prefetchWorkers {
		t.Errorf("%d files were open at once", most)
	}
	if s.sockets.Load() > 3*prefetchWorkers {
		t.Errorf("%d connections for %d files", s.sockets.Load(), count)
	}
	last, total := int64(0), int64(0)
	for _, line := range strings.Split(out.String(), "\n") {
		var done int64
		if n, _ := fmt.Sscanf(line, "RYOSTORE-PROGRESS download %d %d", &done, &total); n != 2 {
			continue
		}
		if done < last {
			t.Fatalf("progress went back from %d to %d", last, done)
		}
		last = done
	}
	if total == 0 || last != total {
		t.Errorf("progress ended at %d of %d", last, total)
	}
	if r, err := readReceipt("subshells", entry.ID); err != nil || len(r.Files) != count+1 {
		t.Fatalf("receipt has %d files, %v", len(r.Files), err)
	}
}

// A server that says "too many" is asked again later, by fewer workers.
func TestInstallSlowsDownWhenTheServerAsks(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusForbidden, http.StatusServiceUnavailable} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			quickBackoff(t)
			f := newShellFixture(t)
			entry := f.addCatalogueItem("subshells", "example", testShellManifest(), manyFiles(200), nil)
			var s *slowStore
			s = serveSlowly(t, f, func(w http.ResponseWriter, r *http.Request) bool {
				time.Sleep(time.Millisecond)
				if s.asked.Load() > 50 && s.open.Load() > 4 {
					w.WriteHeader(status)
					return true
				}
				return false
			})
			if err := installExample(context.Background(), entry); err != nil {
				t.Fatal(err)
			}
			if s.asked.Load() <= 200 {
				t.Fatal("the server never refused a file")
			}
		})
	}
}

// A server that takes one file at a time still gives the whole item: the workers
// that are too many leave instead of coming back together.
func TestInstallFromAServerThatTakesOneFileAtATime(t *testing.T) {
	quickBackoff(t)
	f := newShellFixture(t)
	entry := f.addCatalogueItem("subshells", "example", testShellManifest(), manyFiles(120), nil)
	var s *slowStore
	s = serveSlowly(t, f, func(w http.ResponseWriter, r *http.Request) bool {
		refused := s.open.Load() > 1
		time.Sleep(3 * time.Millisecond)
		if refused {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		return refused
	})
	if err := installExample(context.Background(), entry); err != nil {
		t.Fatal(err)
	}
}

// Retry-After is kept to, and a server that asks for longer than anyone waits
// ends the install.
func TestInstallKeepsToRetryAfter(t *testing.T) {
	quickBackoff(t)
	f := newShellFixture(t)
	entry := f.addCatalogueItem("subshells", "example", testShellManifest(), manyFiles(40), nil)
	var refused atomic.Bool
	wait := "1"
	serveSlowly(t, f, func(w http.ResponseWriter, r *http.Request) bool {
		if !refused.CompareAndSwap(false, true) {
			return false
		}
		w.Header().Set("Retry-After", wait)
		w.WriteHeader(http.StatusTooManyRequests)
		return true
	})
	start := time.Now()
	if err := installExample(context.Background(), entry); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took < time.Second {
		t.Errorf("came back after %s", took)
	}
	refused.Store(false)
	wait = "3600"
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	start = time.Now()
	var said *HTTPStatusError
	if err := installExample(context.Background(), entry); !errors.As(err, &said) || said.Status != http.StatusTooManyRequests {
		t.Fatalf("error %v", err)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("gave up after %s", took)
	}
}

// A file that is missing or wrong ends the install at once and leaves nothing
// installed; the good files stay in the cache, so the next try goes on there.
func TestInstallStopsAtABadFileAndResumes(t *testing.T) {
	quickBackoff(t)
	for name, spoil := range map[string]func(http.ResponseWriter){
		"missing":    func(w http.ResponseWriter) { w.WriteHeader(http.StatusNotFound) },
		"wrong hash": func(w http.ResponseWriter) { fmt.Fprint(w, "Item { property int n: 666 }\n") },
		"too long":   func(w http.ResponseWriter) { w.Write(make([]byte, 1<<20)) },
	} {
		t.Run(name, func(t *testing.T) {
			f := newShellFixture(t)
			entry := f.addCatalogueItem("subshells", "example", testShellManifest(), manyFiles(600), nil)
			var spoiled atomic.Bool
			spoiled.Store(true)
			var mu sync.Mutex
			served := map[string]int{}
			s := serveSlowly(t, f, func(w http.ResponseWriter, r *http.Request) bool {
				time.Sleep(time.Millisecond)
				if spoiled.Load() && strings.HasSuffix(r.URL.Path, "/File300.qml") {
					spoil(w)
					return true
				}
				mu.Lock()
				served[r.URL.Path]++
				mu.Unlock()
				return false
			})
			err := installExample(context.Background(), entry)
			if err == nil || !strings.Contains(err.Error(), "File300.qml") {
				t.Fatalf("error %v", err)
			}
			first := s.asked.Load()
			if first > 500 {
				t.Errorf("%d files were asked for after the bad one", first)
			}
			if _, err := readReceipt("subshells", entry.ID); err == nil {
				t.Fatal("a broken item was installed")
			}
			spoiled.Store(false)
			if err := installExample(context.Background(), entry); err != nil {
				t.Fatal(err)
			}
			if all := s.asked.Load(); all > 600+2*prefetchWorkers {
				t.Errorf("%d requests: the second try fetched finished files again", all)
			}
		})
	}
}

// Cancelling stops every file that is on its way.
func TestCancelStopsEveryDownload(t *testing.T) {
	f := newShellFixture(t)
	entry := f.addCatalogueItem("subshells", "example", testShellManifest(), manyFiles(400), nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := serveSlowly(t, f, func(w http.ResponseWriter, r *http.Request) bool {
		<-r.Context().Done()
		return true
	})
	go func() {
		for end := time.Now().Add(2 * time.Second); s.open.Load() < 4 && time.Now().Before(end); {
			time.Sleep(time.Millisecond)
		}
		cancel()
	}()
	if err := installExample(ctx, entry); !errors.Is(err, context.Canceled) {
		t.Fatalf("error %v", err)
	}
	if asked := s.asked.Load(); asked > prefetchWorkers {
		t.Errorf("%d files were asked for", asked)
	}
	for deadline := time.Now().Add(5 * time.Second); s.open.Load() > 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d downloads still run", s.open.Load())
		}
	}
}
