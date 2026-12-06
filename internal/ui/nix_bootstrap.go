package ui

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func installNix() error {
	if os.Getenv("RYOMARKET_PREVIEW") == "1" {
		return fmt.Errorf("Nix installation is disabled in the preview build")
	}
	if _, err := exec.LookPath("nix"); err == nil {
		return nil
	}
	if os.Geteuid() == 0 {
		return fmt.Errorf("Open RyoMarket as your normal user, not root")
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return fmt.Errorf("Automatic Nix setup requires systemd. Install Nix for your distribution, then return to setup.")
	}
	if data, err := os.ReadFile("/sys/fs/selinux/enforce"); err == nil && strings.TrimSpace(string(data)) == "1" {
		return fmt.Errorf("Automatic Nix setup is not supported with enforcing SELinux. Use the distribution-specific Nix instructions.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	if err := exec.CommandContext(ctx, "sudo", "-n", "true").Run(); err != nil {
		return fmt.Errorf("Nix needs administrator approval. Authenticate in a terminal or install Nix using nixos.org/download, then retry. Flatpak is still available.")
	}
	dir, err := os.MkdirTemp("", "ryomarket-nix-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	script := filepath.Join(dir, "install")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://nixos.org/nix/install", nil)
	if err != nil {
		return err
	}
	client := http.Client{Timeout: 90 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 8 {
			return fmt.Errorf("invalid installer redirect")
		}
		return nil
	}}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("Nix installer download: %s", res.Status)
	}
	f, err := os.OpenFile(script, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(f, io.LimitReader(res.Body, 2<<20))
	closeErr := f.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if n == 0 || n >= 2<<20 {
		return fmt.Errorf("invalid installer response")
	}
	base := os.Getenv("XDG_STATE_HOME")
	home, _ := os.UserHomeDir()
	if base == "" {
		base = filepath.Join(home, ".local", "state")
	}
	logDir := filepath.Join(base, "ryomarket")
	if err := os.MkdirAll(logDir, 0700); err != nil {
		return err
	}
	logPath := filepath.Join(logDir, "nix-install.log")
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := exec.CommandContext(ctx, "sh", script, "--daemon", "--yes")
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("Nix setup failed. Review %s or continue with Flatpak.", logPath)
	}
	paths := []string{"/nix/var/nix/profiles/default/bin", filepath.Join(home, ".nix-profile", "bin")}
	if err := os.Setenv("PATH", strings.Join(paths, ":")+":"+os.Getenv("PATH")); err != nil {
		return err
	}
	if err := exec.CommandContext(ctx, "nix", "--version").Run(); err != nil {
		return fmt.Errorf("Nix installation could not be verified. Review %s", logPath)
	}
	if err := exec.CommandContext(ctx, "nix", "--extra-experimental-features", "nix-command flakes", "store", "ping").Run(); err != nil {
		return fmt.Errorf("Nix store is not ready. Review %s", logPath)
	}
	return nil
}
