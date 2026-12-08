package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

const oldRev = "1111111111111111111111111111111111111111"
const newRev = "2222222222222222222222222222222222222222"
const nextRev = "3333333333333333333333333333333333333333"

func archive(t *testing.T, headers ...tar.Header) []byte {
	t.Helper()
	var data bytes.Buffer
	gz := gzip.NewWriter(&data)
	tw := tar.NewWriter(gz)
	for _, h := range headers {
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			if _, err := tw.Write(bytes.Repeat([]byte("a"), int(h.Size))); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestArchiveExtraction(t *testing.T) {
	data := archive(t, tar.Header{Name: "bin/ryostore-app", Mode: 0755, Size: 3}, tar.Header{Name: "share/ryostore/registry.json", Mode: 0644, Size: 2})
	root := t.TempDir()
	if err := unpack(bytes.NewReader(data), root); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(root, "bin", "ryostore-app")); err != nil || string(b) != "aaa" {
		t.Fatalf("wrong extracted binary: %q, %v", b, err)
	}
	if info, err := os.Stat(filepath.Join(root, "bin", "ryostore-app")); err != nil || info.Mode().Perm()&0111 == 0 {
		t.Fatal("not executable")
	}
	for _, h := range []tar.Header{
		{Name: "../outside", Size: 1, Mode: 0644},
		{Name: "/etc/outside", Size: 1, Mode: 0644},
		{Name: "bin/../../outside", Size: 1, Mode: 0644},
		{Name: "bin/link", Typeflag: tar.TypeSymlink, Linkname: "/etc"},
		{Name: "bin/hardlink", Typeflag: tar.TypeLink, Linkname: "/etc/passwd"},
		{Name: "other/file", Size: 1, Mode: 0644},
	} {
		if err := unpack(bytes.NewReader(archive(t, h)), t.TempDir()); err == nil {
			t.Fatalf("accepted unsafe archive entry: %s", h.Name)
		}
	}
	duplicate := tar.Header{Name: "bin/ryostore-app", Mode: 0755, Size: 1}
	if err := unpack(bytes.NewReader(archive(t, duplicate, duplicate)), t.TempDir()); err == nil {
		t.Fatal("accepted duplicate file")
	}
}

func TestReleaseDigest(t *testing.T) {
	data := []byte("release bytes")
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	for _, tc := range []struct {
		body []byte
		size int64
		hash string
		ok   bool
	}{
		{data, int64(len(data)), digest, true},
		{[]byte("corrupt bytes"), int64(len(data)), digest, false},
		{data, int64(len(data) - 1), digest, false},
		{data, int64(len(data) + 1), digest, false},
		{data, int64(len(data)), "", false},
	} {
		f, err := os.CreateTemp(t.TempDir(), "archive")
		if err != nil {
			t.Fatal(err)
		}
		err = verifyArchive(bytes.NewReader(tc.body), f, tc.hash, tc.size)
		f.Close()
		if (err == nil) != tc.ok {
			t.Fatalf("wrong result %v", err)
		}
	}
}

func TestGenerationSelectionAndPruning(t *testing.T) {
	c := Config{Root: t.TempDir(), Revision: oldRev, Base: oldRev, Edition: "hyperion", Mode: "nix"}
	g := generation{Revision: newRev, Base: oldRev, Mode: c.Mode, Edition: c.Edition}
	if err := writeJSON(filepath.Join(c.Root, "current.json"), g); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.active(); !ok {
		t.Fatal("valid generation ignored")
	}
	updated := c
	updated.Base = nextRev
	if _, ok := updated.active(); ok {
		t.Fatal("old generation overrides newer system package")
	}
	for _, rev := range []string{oldRev, newRev, nextRev} {
		if err := os.MkdirAll(c.directory(rev), 0700); err != nil {
			t.Fatal(err)
		}
	}
	inUse, err := c.generationLock(oldRev, false)
	if err != nil {
		t.Fatal(err)
	}
	c.prune(newRev)
	if _, err := os.Stat(c.directory(oldRev)); err != nil {
		t.Fatal("deleted running generation")
	}
	if _, err := os.Stat(c.directory(nextRev)); !os.IsNotExist(err) {
		t.Fatal("unused generation retained")
	}
	inUse.Close()
	c.prune(newRev)
	if _, err := os.Stat(c.directory(oldRev)); !os.IsNotExist(err) {
		t.Fatal("unused generation not removed")
	}
	if err := os.WriteFile(filepath.Join(c.Root, "rejected-"+newRev), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.active(); ok {
		t.Fatal("rejected update is launchable")
	}
}

func TestUpdateStagesOnlyNewerMainRevision(t *testing.T) {
	if runtime.GOOS != "linux" || os.Geteuid() == 0 {
		t.Skip("user-level Linux updater")
	}
	t.Setenv("RYOSTORE_APP_PREVIEW", "")
	t.Setenv("RYOSTORE_NO_UPDATE", "")
	c := Config{Root: t.TempDir(), Revision: oldRev, Base: oldRev, Edition: "hyperion", Mode: "nix"}
	published := newRev
	main := newRev
	relation := "ahead"
	var responseMu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		responseMu.Lock()
		defer responseMu.Unlock()
		switch {
		case r.URL.Path == "/releases/latest":
			fmt.Fprintf(w, `{"tag_name":"ryostore-%s","draft":false,"prerelease":false}`, published)
		case r.URL.Path == "/branches/main":
			fmt.Fprintf(w, `{"commit":{"sha":"%s"}}`, main)
		case strings.HasPrefix(r.URL.Path, "/compare/"):
			fmt.Fprintf(w, `{"status":"%s"}`, relation)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	original := apiBase
	apiBase = server.URL
	defer func() { apiBase = original }()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	nix := filepath.Join(bin, "nix")
	// Substitute the Nix process, not the network/activation logic.
	script := fmt.Sprintf(`#!%s
set -e
while [[ $# -gt 0 ]]; do
  if [[ $1 == --out-link ]]; then shift; out=$1; fi
  shift
done
mkdir -p "$out/bin"
cat > "$out/bin/ryostore-app" <<'FIXTURE'
#!%s
printf '%%s\n' %s
FIXTURE
chmod +x "$out/bin/ryostore-app"
`, bash, bash, newRev)
	if err = os.WriteFile(nix, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err = c.check(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if g, ok := c.active(); !ok || g.Revision != newRev {
		t.Fatalf("update not activated: %+v", g)
	}
	responseMu.Lock()
	published = nextRev
	main = oldRev
	relation = "diverged"
	responseMu.Unlock()
	if err = c.check(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if g, _ := c.active(); g.Revision != newRev {
		t.Fatal("diverged commit replaced current update")
	}
	responseMu.Lock()
	relation = "ahead"
	main = nextRev
	responseMu.Unlock()
	if err = os.WriteFile(nix, []byte("#!"+bash+"\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err = c.check(context.Background(), true); err == nil {
		t.Fatal("failed build treated as successful")
	}
	if g, _ := c.active(); g.Revision != newRev {
		t.Fatal("failed build replaced current update")
	}
	if _, err = os.Stat(c.directory(nextRev)); !os.IsNotExist(err) {
		t.Fatal("failed staging directory retained")
	}
}

func TestLaunchFailureFallsBack(t *testing.T) {
	if runtime.GOOS != "linux" || os.Geteuid() == 0 {
		t.Skip("user-level Linux updater")
	}
	t.Setenv("RYOSTORE_APP_PREVIEW", "")
	t.Setenv("RYOSTORE_NO_UPDATE", "")
	c := Config{Root: t.TempDir(), Revision: oldRev, Base: oldRev, Edition: "default", Mode: "nix"}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Fatal(err)
	}
	exe := c.executable(newRev)
	if err = os.MkdirAll(filepath.Dir(exe), 0700); err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf("#!%s\nif [[ $1 == --verify-update ]]; then printf '%%s\\n' %s; exit 0; fi\nexit 1\n", bash, newRev)
	if err = os.WriteFile(exe, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	if err = writeJSON(filepath.Join(c.Root, "current.json"), generation{Revision: newRev, Base: oldRev, Edition: c.Edition, Mode: c.Mode}); err != nil {
		t.Fatal(err)
	}
	if c.Launch(nil) {
		t.Fatal("broken update did not fall back")
	}
	if _, ok := c.active(); ok {
		t.Fatal("failed generation selected again")
	}
}

func TestUnpublishedMainIsNotUpToDate(t *testing.T) {
	if runtime.GOOS != "linux" || os.Geteuid() == 0 {
		t.Skip("user-level Linux updater")
	}
	t.Setenv("RYOSTORE_APP_PREVIEW", "")
	t.Setenv("RYOSTORE_NO_UPDATE", "")
	c := Config{Root: t.TempDir(), Revision: oldRev, Base: oldRev, Edition: "hyperion", Mode: "nix"}
	for _, tc := range []struct{ main, want string }{
		{oldRev, "Latest tested Ryostore build installed."},
		{newRev, "Newer main build " + newRev[:8] + " exists, but no tested update has been published yet."},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/releases/latest":
				fmt.Fprintf(w, `{"tag_name":"ryostore-%s"}`, oldRev)
			case "/branches/main":
				fmt.Fprintf(w, `{"commit":{"sha":"%s"}}`, tc.main)
			case "/compare/" + oldRev + "..." + newRev:
				fmt.Fprint(w, `{"status":"ahead"}`)
			default:
				http.NotFound(w, r)
			}
		}))
		original := apiBase
		apiBase = server.URL
		err := c.check(context.Background(), true)
		apiBase = original
		server.Close()
		if err != nil {
			t.Fatal(err)
		}
		var result status
		if err := readJSON(filepath.Join(c.Root, "status.json"), &result); err != nil {
			t.Fatal(err)
		}
		if result.Message != tc.want || result.Checked.IsZero() || result.Attempted.IsZero() {
			t.Fatalf("incorrect update status: %+v", result)
		}
		if _, ok := c.active(); ok {
			t.Fatal("unpublished revision was staged")
		}
	}
}
