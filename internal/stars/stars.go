// Package stars knows how many people starred a project on GitHub. GitHub
// answers a computer without an account a few times a minute, so projects are
// asked about together and the answers are kept for days.
package stars

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	freshFor = 3 * 24 * time.Hour
	together = 6   // projects in one question; GitHub takes 256 characters
	longest  = 240 // of a question
	gather   = 350 * time.Millisecond
	pause    = time.Minute // when GitHub has had enough and does not say for how long
)

// Project is what GitHub says about one. Stars is -1 when it knows none.
type Project struct {
	Stars    int       `json:"stars"`
	Pushed   time.Time `json:"pushed,omitzero"`
	Archived bool      `json:"archived,omitempty"`
	At       time.Time `json:"at"`
}

// Book keeps the answers. Changed is called from another goroutine when there
// are new ones.
type Book struct {
	Changed func()

	file  string
	api   string
	mu    sync.Mutex
	known map[string]Project
	queue []string
	busy  bool
}

func Open(file string, changed func()) *Book {
	b := &Book{Changed: changed, file: file, api: "https://api.github.com", known: map[string]Project{}}
	if data, err := os.ReadFile(file); err == nil {
		_ = json.Unmarshal(data, &b.known)
	}
	if b.known == nil {
		b.known = map[string]Project{}
	}
	return b
}

var name = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// Of is what is known about a project now. What is not known, or old, is asked.
func (b *Book) Of(owner, repo string) (Project, bool) {
	if b == nil || !name.MatchString(owner) || !name.MatchString(repo) {
		return Project{}, false
	}
	key := strings.ToLower(owner + "/" + repo)
	b.mu.Lock()
	defer b.mu.Unlock()
	p, ok := b.known[key]
	if (!ok || time.Since(p.At) > freshFor) && !slices.Contains(b.queue, key) {
		b.queue = append(b.queue, key)
		if !b.busy {
			b.busy = true
			go b.work()
		}
	}
	return p, ok && p.Stars >= 0
}

// work asks until nothing is left to ask. The last asked for come first: those
// are the ones on show.
func (b *Book) work() {
	for {
		time.Sleep(gather)
		b.mu.Lock()
		var keys []string
		length := 0
		for i := len(b.queue) - 1; i >= 0 && len(keys) < together; i-- {
			if length += len(b.queue[i]) + len("repo: "); length > longest && len(keys) > 0 {
				break
			}
			keys = append(keys, b.queue[i])
		}
		if len(keys) == 0 {
			b.busy = false
			b.mu.Unlock()
			return
		}
		b.mu.Unlock()

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		found, wait, err := b.ask(ctx, keys)
		cancel()
		b.mu.Lock()
		if err != nil {
			if wait == 0 { // no network: the next page asks again
				b.queue, b.busy = nil, false
				b.mu.Unlock()
				return
			}
			b.mu.Unlock()
			time.Sleep(wait)
			continue
		}
		for _, key := range keys {
			p, ok := found[key]
			if !ok {
				p.Stars = -1 // gone, renamed or private
			}
			p.At = time.Now()
			b.known[key] = p
		}
		b.queue = slices.DeleteFunc(b.queue, func(key string) bool { return slices.Contains(keys, key) })
		data, _ := json.Marshal(b.known)
		b.mu.Unlock()
		if os.MkdirAll(filepath.Dir(b.file), 0o755) == nil && os.WriteFile(b.file+".tmp", data, 0o644) == nil {
			_ = os.Rename(b.file+".tmp", b.file)
		}
		if b.Changed != nil {
			b.Changed()
		}
	}
}

type answer struct {
	FullName string    `json:"full_name"`
	Stars    int       `json:"stargazers_count"`
	Pushed   time.Time `json:"pushed_at"`
	Archived bool      `json:"archived"`
}

// ask puts one question. wait is how long GitHub wants to be left alone.
func (b *Book) ask(ctx context.Context, keys []string) (found map[string]Project, wait time.Duration, err error) {
	found = map[string]Project{}
	var all struct {
		Items []answer `json:"items"`
	}
	question := url.QueryEscape("repo:" + strings.Join(keys, " repo:"))
	_, wait, err = b.get(ctx, b.api+"/search/repositories?per_page=100&q="+question, &all)
	if err != nil {
		return nil, wait, err
	}
	for _, a := range all.Items {
		found[strings.ToLower(a.FullName)] = Project{Stars: a.Stars, Pushed: a.Pushed, Archived: a.Archived}
	}
	for _, key := range keys {
		if _, ok := found[key]; ok {
			continue
		}
		// a search does not follow a project to its new name
		var one answer
		if status, _, err := b.get(ctx, b.api+"/repos/"+key, &one); err == nil && status == http.StatusOK {
			found[key] = Project{Stars: one.Stars, Pushed: one.Pushed, Archived: one.Archived}
		}
	}
	return found, 0, nil
}

func (b *Book) get(ctx context.Context, address string, into any) (status int, wait time.Duration, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Ryostore (+https://github.com/Ryoku-dev)")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return res.StatusCode, 0, json.NewDecoder(res.Body).Decode(into)
	case http.StatusUnprocessableEntity, http.StatusNotFound: // it knows none of them
		return res.StatusCode, 0, nil
	case http.StatusForbidden, http.StatusTooManyRequests:
		wait = pause
		var reset int64
		if _, err := fmt.Sscan(res.Header.Get("X-RateLimit-Reset"), &reset); err == nil {
			wait = min(max(time.Until(time.Unix(reset, 0))+time.Second, time.Second), time.Hour)
		}
		return res.StatusCode, wait, errors.New("GitHub asks to wait")
	}
	return res.StatusCode, 0, errors.New("GitHub answered " + res.Status)
}

// Short is a number of stars as people say it: 940, 1.2k, 52k.
func Short(n int) string {
	switch {
	case n < 1000:
		return fmt.Sprint(n)
	case n < 9950:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1000), ".0") + "k"
	case n < 999_500:
		return fmt.Sprintf("%dk", (n+500)/1000)
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1_000_000), ".0") + "M"
}
