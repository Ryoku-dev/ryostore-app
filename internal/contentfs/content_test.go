package contentfs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompactAliases(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "original.png"), []byte("payload"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, aliasFile), []byte(`{"copy.png":"original.png"}`), 0644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"original.png", "copy.png"} {
		raw, err := ReadFile(root, name)
		if err != nil || string(raw) != "payload" {
			t.Fatalf("%s: %q %v", name, raw, err)
		}
	}
	for _, name := range []string{"../outside", "missing.png", aliasFile} {
		if _, err := Resolve(root, name); err == nil {
			t.Fatalf("accepted %s", name)
		}
	}
}

func TestRejectUnsafeAlias(t *testing.T) {
	for _, raw := range []string{`{"copy":"../outside"}`, `{"copy":"other","other":"copy"}`, `{"copy":"copy"}`, `{"copy":".ryostore-aliases.json"}`} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, aliasFile), []byte(raw), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := Resolve(root, "copy"); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(outside, []byte("private"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "original")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, aliasFile), []byte(`{"copy":"original"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(root, "copy"); err == nil {
		t.Fatal("alias escaped root")
	}
}
