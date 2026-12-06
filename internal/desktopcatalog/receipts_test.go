package desktopcatalog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReceiptsKeepOwnershipAndPartialParts(t *testing.T) {
	root := t.TempDir()
	write := func(rel, data string) {
		t.Helper()
		name := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("barstyles/glasspane.json", `{"category":"barstyles","id":"glasspane","version":"0.1.0"}`)
	write("sources/dev/subshells/glasspane.json", `{"category":"subshells","id":"glasspane","source":"dev","version":"0.5.0","parts":["bar"]}`)
	write("subshells/bad.json", `{"category":"subshells","id":"wrong","version":"1"}`)
	receipts, problems := ReadReceipts(root)
	if len(receipts) != 2 || len(problems) != 1 {
		t.Fatalf("receipts=%v problems=%v", receipts, problems)
	}
	entries, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	bar := Filter(entries, "bar", "glasspane")[0]
	launcher := Filter(entries, "launcher", "glasspane")[0]
	for _, r := range receipts {
		if !r.Holds(bar) || r.Holds(launcher) {
			t.Fatal("receipt invented installed launcher")
		}
	}
	if bar.Release.Version != "0.5.0" {
		t.Fatal("receipt masked available release")
	}
}
