package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/Ryoku-dev/ryostore-attempt-3/internal/catalog"
)

func nixInstallCommand(systemd, selinux bool) string {
	mode := "--no-daemon"
	if systemd && !selinux {
		mode = "--daemon"
	}
	return "curl -fsSL https://nixos.org/nix/install | sh -s -- " + mode
}

func hostNixInstallCommand() string {
	_, systemdErr := os.Stat("/run/systemd/system")
	_, selinuxErr := os.Stat("/sys/fs/selinux/enforce")
	return nixInstallCommand(systemdErr == nil, selinuxErr == nil)
}

func installNix() error {
	if os.Getenv("RYOSTORE_APP_PREVIEW") == "1" {
		return fmt.Errorf("Installation detection is disabled in this preview.")
	}
	if !catalog.DiscoverNix() {
		return fmt.Errorf("Nix not detected yet. Run the command in your terminal, then check again.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "nix", "--extra-experimental-features", "nix-command flakes", "store", "ping").Run(); err != nil {
		return fmt.Errorf("Nix was found, but its store is not ready. Finish terminal setup and try again.")
	}
	return nil
}
