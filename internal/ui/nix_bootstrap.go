package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/Ryoku-dev/ryomarket/internal/catalog"
)

const nixInstallCommand = "curl -fsSL https://nixos.org/nix/install | sh -s -- --daemon"

func installNix() error {
	if os.Getenv("RYOMARKET_PREVIEW") == "1" {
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
