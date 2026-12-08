package nixconfig

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// A NixOS configuration that imports the module under the old name keeps
// using that file: its packages stay visible, changes go to it, and the
// configuration is not rewritten.
func TestOldNameModuleKeepsWorking(t *testing.T) {
	temp := t.TempDir()
	oldModule, oldLegacy, oldConfig := modulePath, legacyModulePath, configPath
	oldUID, oldRebuild := effectiveUID, rebuildSystem
	defer func() {
		modulePath, legacyModulePath, configPath = oldModule, oldLegacy, oldConfig
		effectiveUID, rebuildSystem = oldUID, oldRebuild
	}()
	modulePath, legacyModulePath, configPath = temp+"/ryostore-app.nix", temp+"/ryomarket.nix", temp+"/configuration.nix"
	effectiveUID = func() int { return 0 }
	rebuildSystem = func() error { return nil }
	config := "{ ... }: { imports = [ ./ryomarket.nix ]; }\n"
	if err := os.WriteFile(configPath, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	module := "{ pkgs, ... }:\n\n{\n  environment.systemPackages = with pkgs; [\n    firefox\n  ];\n}\n"
	if err := os.WriteFile(legacyModulePath, []byte(module), 0o644); err != nil {
		t.Fatal(err)
	}

	if !Supported() || !Has("firefox") {
		t.Fatal("an installation made under the old name is not seen")
	}
	if err := Apply("obs-studio", true); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(legacyModulePath)
	if !strings.Contains(string(got), "obs-studio") || !strings.Contains(string(got), "firefox") {
		t.Fatalf("the old module was not the one changed:\n%s", got)
	}
	if _, err := os.Stat(modulePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a second module was created beside the old one")
	}
	if after, _ := os.ReadFile(configPath); string(after) != config {
		t.Fatalf("the configuration was rewritten:\n%s", after)
	}
}
