package provider

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// envAsks stands in for a package manager: it writes down what it was called with
// and the few variables that decide the language it answers in.
const envAsks = `{
  printf 'ran %s\n' "$*"
  printf 'LC_ALL=%s\n' "$LC_ALL"
  printf 'LANG=%s\n' "$LANG"
  printf 'LANGUAGE=%s\n' "${LANGUAGE+set}"
  printf 'HOME=%s\n' "$HOME"
} >> "$dir/env-calls"`

// fakeBin writes stand-ins into a directory of its own and puts only that
// directory on PATH, so no real pkexec or package manager can be reached. The
// scripts name their own marker file and use no other command.
func fakeBin(t *testing.T, scripts map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range scripts {
		script := "#!/bin/sh\ndir='" + dir + "'\n" + body + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	return dir
}

// The Store reads English lines to say why something failed, so a manager started
// from an app's page must answer in English on a Spanish system too. gpk did this
// for its own check but left LANGUAGE in place, which some programs still follow.
func TestExecRunnerRunsTheManagerInEnglish(t *testing.T) {
	t.Setenv("LANG", "es_ES.UTF-8")
	t.Setenv("LC_ALL", "es_ES.UTF-8")
	t.Setenv("LANGUAGE", "es:en")
	t.Setenv("HOME", "/home/una")
	// pkexec runs its arguments, so the elevated step reaches the same stand-in
	dir := fakeBin(t, map[string]string{
		"dnf":    envAsks,
		"pkexec": `exec "$@"`,
	})

	for _, step := range []Step{
		{Title: "Install cowsay", Executable: "dnf", Args: []string{"install", "-y", "cowsay"}},
		{Title: "Remove cowsay", Executable: "dnf", Args: []string{"remove", "-y", "cowsay"}, Elevated: true},
	} {
		if _, err := (ExecRunner{}).Run(context.Background(), step); err != nil {
			t.Fatalf("%s: %v", step.Title, err)
		}
	}

	raw, err := os.ReadFile(filepath.Join(dir, "env-calls"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	// both steps must reach the program itself, the elevated one through pkexec
	for _, want := range []string{"ran install -y cowsay\n", "ran remove -y cowsay\n"} {
		if !strings.Contains(got, want) {
			t.Fatalf("a step never reached the manager, want %q, calls:\n%s", want, got)
		}
	}
	for _, want := range []string{"LC_ALL=C.UTF-8\n", "LANGUAGE=\n", "HOME=/home/una\n"} {
		if !strings.Contains(got, want) {
			t.Fatalf("the manager must see %q, calls:\n%s", want, got)
		}
	}
	if strings.Contains(got, "LANGUAGE=set") {
		t.Fatalf("LANGUAGE must be gone:\n%s", got)
	}
	// the Store's own words stay in the person's language
	if os.Getenv("LANG") != "es_ES.UTF-8" || os.Getenv("LC_ALL") != "es_ES.UTF-8" {
		t.Fatalf("the test process changed: LANG=%s LC_ALL=%s", os.Getenv("LANG"), os.Getenv("LC_ALL"))
	}
}

// The helper builds one environment for the child and leaves this process alone.
func TestCommandEnvKeepsTheRestOfTheEnvironment(t *testing.T) {
	t.Setenv("LC_ALL", "es_ES.UTF-8")
	t.Setenv("LANGUAGE", "es:en")
	t.Setenv("PATH", "/usr/bin")
	env := CommandEnv()
	joined := strings.Join(env, "\n")
	if strings.Contains(joined, "LANGUAGE=") {
		t.Fatalf("LANGUAGE must be gone:\n%s", joined)
	}
	if c := strings.Count(joined, "LC_ALL="); c != 1 {
		t.Fatalf("one LC_ALL only, got %d:\n%s", c, joined)
	}
	if !strings.Contains(joined, "LC_ALL=C.UTF-8") {
		t.Fatalf("the manager must answer in English:\n%s", joined)
	}
	if !strings.Contains(joined, "PATH=/usr/bin") {
		t.Fatalf("the rest of the environment must stand:\n%s", joined)
	}
}
