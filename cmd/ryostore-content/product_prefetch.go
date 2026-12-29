package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// prefetchWorkers is how many files of one install are fetched at once.
	prefetchWorkers = 16
	// prefetchBigFile is held whole in memory, so files past it go one at a time.
	prefetchBigFile = 8 << 20
	prefetchTries   = 6
	// prefetchLinkTries is for a connection that fails, so that a computer
	// without a network hears about it in seconds.
	prefetchLinkTries = 3
	// prefetchMaxWait is the longest a server may ask us to stay away.
	prefetchMaxWait = 2 * time.Minute
)

// prefetchBackoff is the first wait after a server says "too many"; it doubles
// with every further try. A variable so tests do not sleep.
var prefetchBackoff = time.Second

// prefetchProductFiles fills the cache with the files an install still needs,
// many at a time: an item can be thousands of small files, and one request after
// another is minutes of waiting. An item that has an archive comes from there
// first; all is the whole item, for that. Every file passes the size and hash
// check of its manifest row before it is kept. The install then reads the cache
// as it always did.
func prefetchProductFiles(ctx context.Context, cache *Cache, entry ProductEntry, all, files []ProductFile, total int64) error {
	if cache == nil || !cache.hasDownload() || cache.dir == "" || len(files) < 2 {
		return nil
	}
	if _, local := localBase(cache.baseFor(path.Join(entry.Path, files[0].Source))); local {
		return nil
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	p := &prefetch{cache: cache, client: prefetchClient(cache.downloadClient()), total: total}
	p.workers.Store(prefetchWorkers)
	files = p.unpack(ctx, entry, all, files)
	jobs := make(chan ProductFile)
	var wg sync.WaitGroup
	for i := range min(prefetchWorkers, len(files)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// a server that asks for less gets fewer workers; the first always stays
			for int64(i) < p.workers.Load() {
				select {
				case <-ctx.Done():
					return
				case file, more := <-jobs:
					if !more {
						return
					}
					if err := p.fetch(ctx, int64(i), path.Join(entry.Path, file.Source), file); err != nil {
						cancel(fmt.Errorf("%s: %w", file.Source, err))
						return
					}
				}
			}
		}()
	}
feed:
	for _, file := range files {
		select {
		case jobs <- file:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	return context.Cause(ctx)
}

// prefetchClient keeps a connection for every worker. HTTP/2 shares one anyway;
// without this an HTTP/1.1 store would get a new connection for most files.
func prefetchClient(client *http.Client) *http.Client {
	base, ok := client.Transport.(*http.Transport)
	if client.Transport == nil {
		base, ok = http.DefaultTransport.(*http.Transport)
	}
	if !ok {
		return client
	}
	transport := base.Clone()
	transport.MaxIdleConnsPerHost = prefetchWorkers
	transport.ResponseHeaderTimeout = time.Minute // each failed try is made again
	own := *client
	own.Transport = transport
	return &own
}

type prefetch struct {
	cache   *Cache
	client  *http.Client
	total   int64
	done    atomic.Int64
	workers atomic.Int64
	big     sync.Mutex
	mu      sync.Mutex
	until   time.Time
}

func (p *prefetch) add(ctx context.Context, n int64) {
	reportProgress(ctx, "download", p.done.Add(n), p.total)
}

func (p *prefetch) fetch(ctx context.Context, worker int64, rel string, file ProductFile) error {
	if !validProductPath(rel) || file.Size < 0 || file.Size > maxProductFileSize || !productHashPattern.MatchString(file.SHA256) {
		return fmt.Errorf("invalid product fetch %q", rel)
	}
	if file.Size > prefetchBigFile {
		p.big.Lock()
		defer p.big.Unlock()
	}
	if _, ok := cachedProductFile(p.cache, rel, file.Size, file.SHA256); ok {
		p.add(ctx, file.Size)
		return nil
	}
	for try := 1; ; try++ {
		if err := p.wait(ctx); err != nil {
			return err
		}
		data, retryAfter, err := p.get(ctx, rel, file.Size)
		if err == nil {
			if err := validateProductPayload(data, file.Size, file.SHA256); err != nil {
				return err
			}
			p.cache.writeDisk(rel, data)
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		tries := prefetchLinkTries
		var status *HTTPStatusError
		if errors.As(err, &status) {
			if status.Status != http.StatusTooManyRequests && status.Status != http.StatusForbidden && status.Status < 500 {
				return err
			}
			if retryAfter > prefetchMaxWait {
				return err
			}
			tries = prefetchTries
		}
		if try >= tries {
			return err
		}
		p.slowDown(max(retryAfter, prefetchBackoff<<(try-1)), status != nil)
		if worker >= p.workers.Load() {
			// one too many for this server: the install fetches this file by itself later
			return nil
		}
	}
}

// slowDown keeps every worker off the server for a while. When the server itself
// asked for it, half of them stop for good, once for each such pause.
func (p *prefetch) slowDown(wait time.Duration, fewer bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	if fewer && !now.Before(p.until) {
		p.workers.Store(max(1, p.workers.Load()/2))
	}
	if until := now.Add(wait); until.After(p.until) {
		p.until = until
	}
}

func (p *prefetch) wait(ctx context.Context) error {
	for {
		p.mu.Lock()
		left := time.Until(p.until)
		p.mu.Unlock()
		if left <= 0 {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(left):
		}
	}
}

// get is one try at one file. The bytes it counted are taken back when it fails.
func (p *prefetch) get(ctx context.Context, rel string, size int64) (data []byte, retryAfter time.Duration, err error) {
	request, url, err := newCatalogRequest(ctx, p.cache.baseFor(rel), rel)
	if err != nil {
		return nil, 0, err
	}
	response, err := p.client.Do(request)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		seconds, _ := strconv.Atoi(response.Header.Get("Retry-After"))
		return nil, time.Duration(max(0, seconds)) * time.Second, &HTTPStatusError{URL: url, Status: response.StatusCode}
	}
	body := &countingReader{reader: io.LimitReader(response.Body, size+1), count: func(n int64) { p.add(ctx, n) }}
	data, err = io.ReadAll(body)
	if err != nil {
		p.done.Add(-body.read)
	}
	return data, 0, err
}

type countingReader struct {
	reader io.Reader
	count  func(int64)
	read   int64
}

func (r *countingReader) Read(buffer []byte) (int, error) {
	n, err := r.reader.Read(buffer)
	if n > 0 {
		r.read += int64(n)
		r.count(int64(n))
	}
	return n, err
}
