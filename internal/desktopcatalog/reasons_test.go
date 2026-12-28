package desktopcatalog

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// A reason reads in the desktop's language whether the Store or its content
// installer wrote it. The words load once per process, so the Store's side is
// this test run again with a made-up Spanish catalog.
func TestAFailureSaysWhyInTheDesktopsLanguage(t *testing.T) {
	if os.Getenv("REASONS_CHILD") != "1" {
		dir, home := t.TempDir(), t.TempDir()
		put := func(path, text string) {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		put(filepath.Join(dir, "langs.json"), `{"languages":[{"code":"es","name":"Spanish"}]}`)
		put(filepath.Join(dir, "es.json"), `{"%s is not installed":"Falta %s","the %s subshell ships with Ryoku and cannot be removed":"%s viene con Ryoku y se queda"}`)
		put(filepath.Join(home, "shipped/subshells/demo/item.toml"), "id = \"demo\"\nname = \"Demo\"\nversion = \"1\"\nsummary = \"Demo\"\n[shell]\nentry = \"shell.qml\"\nframeHost = \"each\"\n")
		put(filepath.Join(home, "shipped/subshells/demo/shell.qml"), "")
		helper := filepath.Join(home, "ryostore-content")
		if out, err := exec.Command("go", "build", "-o", helper, "../../cmd/ryostore-content").CombinedOutput(); err != nil {
			t.Fatalf("build the content installer: %v\n%s", err, out)
		}
		content, err := filepath.Abs("../../content")
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestAFailureSaysWhyInTheDesktopsLanguage$")
		cmd.Env = append(os.Environ(), "REASONS_CHILD=1", "RYOKU_LANG=es", "RYOKU_I18N_DIR="+dir, "HOME="+home,
			"XDG_CONFIG_HOME="+filepath.Join(home, "config"), "XDG_DATA_HOME="+filepath.Join(home, "data"),
			"XDG_STATE_HOME="+filepath.Join(home, "state"), "XDG_CACHE_HOME="+filepath.Join(home, "cache"),
			"RYOSTORE_APP_PREVIEW=", "RYOSTORE_SHIPPED_ROOT="+filepath.Join(home, "shipped"),
			"RYOSTORE_CONTENT_ROOT="+content, "RYOSTORE_CONTENT_HELPER="+helper)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	entry := Entry{Release: Release{ID: "demo"}, Category: "subshells", Name: "Demo"}
	for _, c := range []struct {
		receipts []Receipt
		want     string
	}{
		{nil, "Falta Demo"},
		{[]Receipt{{Category: "subshells", ID: "demo"}}, "demo viene con Ryoku y se queda"},
	} {
		if err := Remove(context.Background(), entry, c.receipts); err == nil || err.Error() != c.want {
			t.Errorf("Remove said %v, want %q", err, c.want)
		}
	}
}
