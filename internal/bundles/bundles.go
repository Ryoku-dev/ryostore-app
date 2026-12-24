// Package bundles sets up what a bundle offers. A bundle is a folder of mise
// files, one per choice; mise reads the chosen ones and does the installing.
package bundles

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"
)

var (
	ErrClosed = errors.New(i18n.T("The terminal was closed before it finished. What it had installed stays, and you can run it again."))
	ErrFailed = errors.New(i18n.T("It stopped before it finished, and the terminal shows why. What it had installed stays, and you can run it again."))
)

// Dir is where the content helper puts a bundle's files.
func Dir(id string) string {
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, _ := os.UserHomeDir()
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "ryoku", "bundles", id)
}

// Host is this computer's package manager as Ryoku names it, or "" where Ryoku
// does not install packages.
var Host = sync.OnceValue(func() string {
	out, err := exec.Command("ryoku-host", "pkgmgr").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
})

// environ keeps the person's own mise settings out of a bundle, and the bundle
// out of theirs: only the chosen files are read. empty holds an empty config.
func environ(dir, empty string, picks []string) []string {
	return []string{
		"MISE_ENV=" + strings.Join(append(append([]string{}, picks...), Host()), ","),
		"MISE_GLOBAL_CONFIG_FILE=" + filepath.Join(empty, "config.toml"),
		"MISE_CONFIG_DIR=" + empty, "MISE_SYSTEM_CONFIG_DIR=" + empty,
		"MISE_CEILING_PATHS=" + filepath.Dir(dir), "MISE_TRUSTED_CONFIG_PATHS=" + dir,
	}
}

func workspace() (string, error) {
	work, err := os.MkdirTemp("", "ryostore-bundle-")
	if err != nil {
		return "", err
	}
	return work, os.WriteFile(filepath.Join(work, "config.toml"), nil, 0o600)
}

// Installed asks mise which of the choices are all there. Without mise, or
// before the bundle is downloaded, none are.
func Installed(ctx context.Context, dir string, choices []string) map[string]bool {
	found := map[string]bool{}
	work, err := workspace()
	if err != nil {
		return found
	}
	defer os.RemoveAll(work)
	var mu sync.Mutex
	var wait sync.WaitGroup
	for _, id := range choices {
		wait.Go(func() {
			cmd := exec.CommandContext(ctx, "mise", "bootstrap", "status", "--json")
			cmd.Dir, cmd.Env = dir, append(os.Environ(), environ(dir, work, []string{id})...)
			out, err := cmd.Output()
			if err == nil && complete(out) {
				mu.Lock()
				found[id] = true
				mu.Unlock()
			}
		})
	}
	wait.Wait()
	return found
}

// complete reads one choice's status. What belongs to another edition says
// skipped and counts for nothing.
func complete(raw []byte) bool {
	var status struct {
		Packages map[string]struct {
			Packages []struct{ State string }
		}
		Tools []struct{ Installed bool }
	}
	if json.Unmarshal(raw, &status) != nil {
		return false
	}
	have := 0
	for _, manager := range status.Packages {
		for _, p := range manager.Packages {
			switch p.State {
			case "installed":
				have++
			case "skipped":
			default:
				return false
			}
		}
	}
	for _, tool := range status.Tools {
		if !tool.Installed {
			return false
		}
		have++
	}
	return have > 0
}

//go:embed setup.sh
var setupScript string

// openTerminal is the terminal the person chose in Ryoku Settings.
var openTerminal = func(script string) *exec.Cmd {
	return exec.Command("ryoku-app", "terminal", "--", "bash", script)
}

// startLimit is how long a terminal may take to open.
var startLimit = 30 * time.Second

// Setup installs the picks in a terminal, where the password can be asked for
// and what happens can be read, and waits until that is over. The script tells
// how it ended through files, because a terminal may hand its window to
// another process and return at once.
func Setup(ctx context.Context, dir, name string, picks []string) error {
	work, err := workspace()
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	script := "#!/usr/bin/env bash\n"
	for _, pair := range append(environ(dir, work, picks), "BUNDLE="+dir, "BUNDLE_NAME="+name, "WORK="+work) {
		key, value, _ := strings.Cut(pair, "=")
		script += "export " + key + "=" + quote(value) + "\n"
	}
	path := filepath.Join(work, "setup.sh")
	if err := os.WriteFile(path, []byte(script+setupScript), 0o600); err != nil {
		return err
	}
	terminal := openTerminal(path)
	if err := terminal.Start(); err != nil {
		return fmt.Errorf(i18n.T("Could not open a terminal: %w"), err)
	}
	go terminal.Wait()
	for started := time.Now(); ; {
		// the script's process is read before its result, which it writes last
		pid := number(filepath.Join(work, "pid"))
		switch code := number(filepath.Join(work, "exit")); {
		case code == 0:
			return nil
		case code > 0:
			return ErrFailed
		case pid > 0 && errors.Is(syscall.Kill(pid, 0), syscall.ESRCH):
			if number(filepath.Join(work, "exit")) == 0 {
				return nil
			}
			return ErrClosed
		case pid < 0 && time.Since(started) > startLimit:
			return errors.New(i18n.T("The terminal did not open. Choose one in Ryoku Settings under Default apps, and try again."))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
}

// number is what a file says, or -1 until it is there.
func number(path string) int {
	raw, err := os.ReadFile(path)
	if err != nil {
		return -1
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		return -1
	}
	return n
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// Undo takes back what the bundle put in place outside any package manager.
func Undo(ctx context.Context, dir string) error {
	if _, err := exec.LookPath("mise"); err != nil {
		return nil // then nothing of it was ever set up
	}
	work, err := workspace()
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	cmd := exec.CommandContext(ctx, "mise", "run", "undo")
	cmd.Dir, cmd.Env = dir, append(os.Environ(), environ(dir, work, nil)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}
