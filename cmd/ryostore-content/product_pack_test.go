package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type packMember struct {
	tar.Header
	body []byte
}

// goodPack is what the catalogue's workflow makes of files.
func goodPack(files []shellTestFile) []packMember {
	members := []packMember{}
	for _, file := range files {
		members = append(members, packMember{tar.Header{Name: file.path, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(file.body))}, []byte(file.body)})
	}
	return members
}

func zipPack(t *testing.T, members []packMember) []byte {
	t.Helper()
	var out bytes.Buffer
	zipped := gzip.NewWriter(&out)
	archive := tar.NewWriter(zipped)
	for _, member := range members {
		if err := archive.WriteHeader(&member.Header); err != nil {
			t.Fatal(err)
		}
		if _, err := archive.Write(member.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zipped.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// packedStore is the official catalogue with one item, and its archive as pack
// answers it. It returns the item and how many of its files were asked for alone.
func packedStore(t *testing.T, files []shellTestFile, pack http.HandlerFunc) (entry ProductEntry, single func() int, packs func() []string) {
	t.Helper()
	quickBackoff(t)
	f := newShellFixture(t)
	entry = f.addCatalogueItem("subshells", "example", testShellManifest(), files, nil)
	raw := serveCatalogue(t, f, nil)
	asked := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		pack(w, r)
	}))
	t.Cleanup(server.Close)
	before, stall := packBase, packStall
	packBase = server.URL
	t.Cleanup(func() { packBase, packStall = before, stall })
	single = func() int {
		raw.mu.Lock()
		defer raw.mu.Unlock()
		count := 0
		for _, url := range raw.asked {
			if strings.Contains(url, "/subshells/example/") && !strings.Contains(url, "manifest.json") {
				count++
			}
		}
		return count
	}
	return entry, single, func() []string { return asked }
}

func assertInstalled(t *testing.T, entry ProductEntry, count int) {
	t.Helper()
	if r, err := readReceipt("subshells", entry.ID); err != nil || len(r.Files) != count+1 {
		t.Fatalf("receipt has %d files, %v", len(r.Files), err)
	}
}

// An item with an archive is one request; the archive is named by the manifest.
func TestInstallTakesTheArchive(t *testing.T) {
	files := manyFiles(300)
	entry, single, packs := packedStore(t, files, func(w http.ResponseWriter, r *http.Request) { w.Write(zipPack(t, goodPack(files))) })
	var out bytes.Buffer
	reporter := newProgressReporter(&out)
	reporter.interval = 0
	if err := installExample(withProgress(context.Background(), reporter), entry); err != nil {
		t.Fatal(err)
	}
	assertInstalled(t, entry, 300)
	if n := single(); n != 0 {
		t.Errorf("%d files were fetched one by one", n)
	}
	if asked := packs(); len(asked) != 1 || asked[0] != "/"+entry.ManifestSHA256+".tar.gz" {
		t.Errorf("asked for %v", asked)
	}
	if lines := strings.Count(out.String(), "RYOSTORE-PROGRESS download "); lines < 100 {
		t.Errorf("only %d progress lines while the archive came in", lines)
	}
}

// Whatever is wrong with an archive, the item installs all the same, with the
// files of the manifest, and nothing of the archive lands anywhere else.
func TestABadArchiveNeverBreaksAnInstall(t *testing.T) {
	files := manyFiles(100)
	body := func(members ...packMember) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { w.Write(zipPack(t, members)) }
	}
	edit := func(change func(*packMember)) http.HandlerFunc {
		members := goodPack(files)
		change(&members[50])
		return body(members...)
	}
	link := func(kind byte, target string) http.HandlerFunc {
		return edit(func(m *packMember) { m.Typeflag, m.Linkname, m.Size, m.body = kind, target, 0, nil })
	}
	evil := packMember{tar.Header{Typeflag: tar.TypeReg, Mode: 0o4755, Size: 4}, []byte("evil")}
	named := func(name string) http.HandlerFunc {
		one := evil
		one.Name = name
		return body(append([]packMember{one}, goodPack(files)...)...)
	}
	for name, test := range map[string]struct {
		pack   http.HandlerFunc
		single int // at most this many files come one by one
	}{
		"none":            {http.NotFound, 100},
		"server error":    {func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }, 100},
		"a web page":      {func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "<html>") }, 100},
		"empty":           {func(w http.ResponseWriter, r *http.Request) {}, 100},
		"half of it":      {func(w http.ResponseWriter, r *http.Request) { d := zipPack(t, goodPack(files)); w.Write(d[:len(d)/2]) }, 100},
		"other bytes":     {edit(func(m *packMember) { m.body = bytes.Repeat([]byte("x"), len(m.body)) }), 50},
		"wrong size":      {edit(func(m *packMember) { m.body = append(bytes.Clone(m.body), "more"...); m.Size += 4 }), 50},
		"a symlink":       {link(tar.TypeSymlink, "/etc/passwd"), 50},
		"a hard link":     {link(tar.TypeLink, "/etc/passwd"), 50},
		"a file twice":    {body(append(goodPack(files), goodPack(files)...)...), 0},
		"path above":      {named("../../../../evil"), 0},
		"absolute path":   {named("/tmp/ryostore-evil"), 0},
		"not in manifest": {named("qml/evil.qml"), 0},
		"a file missing":  {body(goodPack(files)[1:]...), 1},
	} {
		t.Run(name, func(t *testing.T) {
			entry, single, _ := packedStore(t, files, test.pack)
			if err := installExample(context.Background(), entry); err != nil {
				t.Fatal(err)
			}
			assertInstalled(t, entry, 100)
			if n := single(); n > test.single {
				t.Errorf("%d files came one by one, want at most %d", n, test.single)
			}
			filepath.WalkDir(os.Getenv("HOME"), func(path string, d os.DirEntry, err error) error {
				if strings.Contains(filepath.Base(path), "evil") || d != nil && d.Type()&os.ModeSymlink != 0 {
					t.Errorf("the archive left %s", path)
				}
				return nil
			})
			if _, err := os.Lstat("/tmp/ryostore-evil"); err == nil {
				t.Error("the archive wrote outside the Store")
			}
		})
	}
}

// An archive that unpacks to far more than the item is left as soon as it is
// past the item's size.
func TestAnArchiveCannotGrowPastTheItem(t *testing.T) {
	files := manyFiles(100)
	bomb := packMember{tar.Header{Name: "qml/bomb", Typeflag: tar.TypeReg, Mode: 0o644, Size: 64 << 20}, make([]byte, 64<<20)}
	data := zipPack(t, append([]packMember{bomb}, goodPack(files)...))
	entry, single, _ := packedStore(t, files, func(w http.ResponseWriter, r *http.Request) { w.Write(data) })
	if err := installExample(context.Background(), entry); err != nil {
		t.Fatal(err)
	}
	assertInstalled(t, entry, 100)
	if n := single(); n != 100 {
		t.Errorf("%d files came one by one: the archive was read past its limit", n)
	}
}

// An archive that stops coming is left alone after a while.
func TestAStalledArchiveIsLeft(t *testing.T) {
	files := manyFiles(100)
	data := zipPack(t, goodPack(files))
	entry, single, _ := packedStore(t, files, func(w http.ResponseWriter, r *http.Request) {
		w.Write(data[:len(data)/2])
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	packStall = 200 * time.Millisecond
	start := time.Now()
	if err := installExample(context.Background(), entry); err != nil {
		t.Fatal(err)
	}
	assertInstalled(t, entry, 100)
	if took := time.Since(start); took > 5*time.Second || single() == 0 {
		t.Errorf("took %s, %d files one by one", took, single())
	}
}

// Another store, a small item and an item that is mostly there have no use for
// an archive and ask for none.
func TestOnlyAnOfficialItemThatIsMostlyMissingAsksForAnArchive(t *testing.T) {
	refuse := func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("asked for %s", r.URL.Path)
		http.NotFound(w, r)
	}
	t.Run("small", func(t *testing.T) {
		entry, _, _ := packedStore(t, manyFiles(packMinFiles-1), refuse)
		if err := installExample(context.Background(), entry); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("another store", func(t *testing.T) {
		files := manyFiles(100)
		entry, _, _ := packedStore(t, files, refuse)
		root := filepath.Join(os.Getenv("HOME"), "catalogue")
		server := httptest.NewServer(http.FileServer(http.Dir(root)))
		defer server.Close()
		t.Setenv("RYOSTORE_REVAMPED_BASE", server.URL)
		if err := installExample(context.Background(), entry); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("mostly there", func(t *testing.T) {
		files := manyFiles(200)
		entry, single, _ := packedStore(t, files, refuse)
		cache := newCatalogCache()
		for _, file := range files[:140] {
			cache.writeDisk("subshells/example/"+file.path, []byte(file.body))
		}
		if err := installProduct(context.Background(), cache, "subshells", entry); err != nil {
			t.Fatal(err)
		}
		if n := single(); n != 60 {
			t.Errorf("%d files were fetched, want 60", n)
		}
	})
}
