package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/storeorigin"
)

// packMinFiles is the smallest item the catalogue packs (PACK_FILES in its
// tools/ryostore_tools/packs.py). Fewer files are as fast one by one.
const packMinFiles = 50

var (
	// packBase holds one archive per item version, named by the hash of its
	// manifest. The catalogue's own workflow makes them after a merge.
	packBase = "https://github.com/Ryoku-dev/ryostore/releases/download/packs"
	// packStall is how long a pack may stay silent before it is left alone.
	packStall = 10 * time.Second
)

// unpack fills the cache from the item's archive and returns the files that are
// still missing. all is the whole item, which is what the archive holds. An item
// without an archive, or one that is wrong or stops halfway, is no error: what
// it did not give is fetched file by file.
func (p *prefetch) unpack(ctx context.Context, entry ProductEntry, all, files []ProductFile) []ProductFile {
	if p.cache.source != "" || !storeorigin.IsOfficialURL(p.cache.baseFor(path.Join(entry.Path, entry.Manifest))) {
		return files
	}
	want := map[string]ProductFile{}
	var size, missing int64
	limit := int64(1 << 20)
	for _, file := range all {
		if file.Install {
			size += file.Size
			limit += file.Size + 4096
		}
	}
	for _, file := range files {
		rel := path.Join(entry.Path, file.Source)
		if _, cached := cachedProductFile(p.cache, rel, file.Size, file.SHA256); !cached && validProductPath(rel) && file.Size >= 0 && file.Size <= maxProductFileSize {
			want[file.Source] = file
			missing += file.Size
		}
	}
	if len(want) < packMinFiles || 2*missing < size || !productHashPattern.MatchString(entry.ManifestSHA256) {
		return files
	}
	got := map[string]bool{}
	_ = p.readPack(ctx, packBase+"/"+entry.ManifestSHA256+".tar.gz", limit, func(header *tar.Header, body io.Reader) error {
		file, ok := want[header.Name]
		if !ok {
			return nil // a part this install leaves out, or a file it has
		}
		if header.Typeflag != tar.TypeReg || header.Size != file.Size || got[header.Name] {
			return errors.New("does not fit the manifest")
		}
		counted := &countingReader{reader: body, count: func(n int64) { p.add(ctx, n) }}
		data, err := io.ReadAll(counted)
		if err == nil {
			err = validateProductPayload(data, file.Size, file.SHA256)
		}
		if err != nil {
			p.done.Add(-counted.read)
			return err
		}
		p.cache.writeDisk(path.Join(entry.Path, file.Source), data)
		got[file.Source] = true
		return nil
	})
	left := make([]ProductFile, 0, len(files)-len(got))
	for _, file := range files {
		if !got[file.Source] {
			left = append(left, file)
		}
	}
	return left
}

// readPack streams one archive to member and never lets it grow past limit,
// packed or unpacked. Nothing is written here.
func (p *prefetch) readPack(ctx context.Context, url string, limit int64, member func(*tar.Header, io.Reader) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stalled := time.AfterFunc(packStall, cancel)
	defer stalled.Stop()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	response, err := p.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return &HTTPStatusError{URL: url, Status: response.StatusCode}
	}
	body := &countingReader{reader: io.LimitReader(response.Body, limit), count: func(int64) { stalled.Reset(packStall) }}
	unzipped, err := gzip.NewReader(body)
	if err != nil {
		return err
	}
	archive := tar.NewReader(io.LimitReader(unzipped, limit))
	for {
		header, err := archive.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if err := member(header, archive); err != nil {
			return fmt.Errorf("%s: %w", header.Name, err)
		}
	}
}
