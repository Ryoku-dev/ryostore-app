package provider

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

func TestCommunityProfileSourceIdentity(t *testing.T) {
	v := model.Variant{Kind: model.ProviderNixProfile, Package: "default", FlakeRef: "github:dodo986/valen", ProfileName: "valen", Channel: "community"}
	data := []byte(`{"elements":{"valen":{"active":true,"attrPath":"legacyPackages.x86_64-linux.valen","originalUrl":"flake:nixpkgs"},"default":{"active":true,"attrPath":"packages.x86_64-linux.default","originalUrl":"github:someone/else"},"valen-1":{"active":true,"attrPath":"packages.x86_64-linux.default","originalUrl":"github:dodo986/valen","url":"github:dodo986/valen/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa?narHash=x"}}}`)
	name, _, err := communityProfileMatch(data, v)
	if err != nil || name != "valen-1" {
		t.Fatalf("source matching: %q %v", name, err)
	}
	name, _, err = communityProfileMatch([]byte(`{"elements":{"valen":{"active":true,"attrPath":"packages.x86_64-linux.default","originalUrl":"github:someone/else"}}}`), v)
	if err != nil || name != "" {
		t.Fatalf("unrelated app matched: %q %v", name, err)
	}
}

func TestCommunityProfilePlansAndUpdate(t *testing.T) {
	dir := t.TempDir()
	profile := filepath.Join(dir, "profile.json")
	t.Setenv("RYOSTORE_TEST_PROFILE", profile)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	fake := `#!/bin/sh
case "$3:$4" in
 profile:list) cat "$RYOSTORE_TEST_PROFILE";;
 flake:metadata) printf '%s' '{"locked":{"rev":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}}';;
 *) exit 1;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "nix"), []byte(fake), 0755); err != nil {
		t.Fatal(err)
	}
	put := func(s string) {
		t.Helper()
		if err := os.WriteFile(profile, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(`{"elements":{}}`)
	v := model.Variant{Kind: model.ProviderNixProfile, Package: "default", FlakeRef: "github:dodo986/valen", ProfileName: "valen", Channel: "community"}
	app := model.Application{ID: "community:valen", Name: "Valen"}
	b := NixProfile()
	plan, err := b.Plan(app, model.DistroNixOS, v, Install)
	if err != nil {
		t.Fatal(err)
	}
	step := plan.Steps[0]
	if step.Elevated || strings.Join(step.Args, " ") != "--extra-experimental-features nix-command flakes profile add --refresh github:dodo986/valen#default" {
		t.Fatalf("bad install: %+v", step)
	}
	put(`{"elements":{"valen-1":{"active":true,"attrPath":"packages.x86_64-linux.default","originalUrl":"github:dodo986/valen","url":"github:dodo986/valen/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}}`)
	if !b.Installed(context.Background(), v) {
		t.Fatal("installed upstream app not detected")
	}
	if !b.(UpdateChecker).UpdateAvailable(context.Background(), v) {
		t.Fatal("upstream revision change not detected")
	}
	for _, op := range []Operation{Remove, Update} {
		plan, err = b.Plan(app, model.DistroNixOS, v, op)
		if err != nil {
			t.Fatal(err)
		}
		args := plan.Steps[0].Args
		if args[len(args)-1] != "valen-1" || plan.Steps[0].Elevated {
			t.Fatalf("unsafe selector: %+v", plan)
		}
	}
	if _, err = b.Plan(app, model.DistroNixOS, v, Install); err == nil {
		t.Fatal("duplicate install allowed")
	}
	put(`{"elements":{"valen-1":{"active":true,"attrPath":"packages.x86_64-linux.default","originalUrl":"github:another/project"}}}`)
	if _, err = b.Plan(app, model.DistroNixOS, v, Remove); err == nil {
		t.Fatal("unrelated removal allowed")
	}
}
