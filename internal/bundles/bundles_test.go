package bundles

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCompleteCountsOnlyThisEdition(t *testing.T) {
	for raw, want := range map[string]bool{
		`{"packages":{"pacman":{"packages":[{"state":"installed"}]},"dnf":{"packages":[{"state":"skipped"}]}},"tools":[]}`: true,
		`{"packages":{"pacman":{"packages":[{"state":"installed"},{"state":"missing"}]}}}`:                                 false,
		`{"packages":{"dnf":{"packages":[{"state":"skipped"}]}}}`:                                                          false,
		`{"packages":{},"tools":[{"installed":true}]}`:                                                                     true,
		`{"packages":{},"tools":[{"installed":false}]}`:                                                                    false,
		`mise ERROR`: false,
	} {
		if got := complete([]byte(raw)); got != want {
			t.Errorf("complete(%s) = %v", raw, got)
		}
	}
}

// fakeMise stands in for mise and writes down how it was called.
func fakeMise(t *testing.T, body string) (dir, log string) {
	t.Helper()
	bin := t.TempDir()
	log = filepath.Join(bin, "log")
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("mise", `echo "$MISE_ENV: $*" >> '`+log+"'\n"+body)
	write("sudo", "exit 1")
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	old := openTerminal
	t.Cleanup(func() { openTerminal = old })
	openTerminal = func(script string) *exec.Cmd { return exec.Command("bash", script) }
	return filepath.Join(t.TempDir()), log
}

func TestSetupRunsOnlyThePicksAndReportsTheEnd(t *testing.T) {
	dir, log := fakeMise(t, "")
	if err := Setup(context.Background(), dir, "Player's bundle", []string{"steam", "heroic"}); err != nil {
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(log)
	want := "steam,heroic," + Host()
	if got := string(calls); got != want+": upgrade --yes\n"+want+": bootstrap --yes\n" {
		t.Errorf("mise was called with:\n%s", got)
	}

	dir, _ = fakeMise(t, "exit 3")
	if err := Setup(context.Background(), dir, "Gamer", []string{"steam"}); !errors.Is(err, ErrFailed) {
		t.Errorf("a failed setup said %v", err)
	}
}

func TestSetupNoticesAClosedTerminal(t *testing.T) {
	dir, _ := fakeMise(t, `kill -9 "$PPID"`)
	if err := Setup(context.Background(), dir, "Gamer", []string{"steam"}); !errors.Is(err, ErrClosed) {
		t.Errorf("a closed terminal said %v", err)
	}
	openTerminal = func(string) *exec.Cmd { return exec.Command("true") }
	old := startLimit
	defer func() { startLimit = old }()
	startLimit = 10 * time.Millisecond
	if err := Setup(context.Background(), dir, "Gamer", nil); err == nil || !strings.Contains(err.Error(), "did not open") {
		t.Errorf("a terminal that never opened said %v", err)
	}
}
