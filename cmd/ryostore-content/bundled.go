package main

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

var bundledContentOnly bool

func runBundledContent(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: ryostore-content <verify|install> <absolute content root> [id version manifest-hash [part ...]]")
	}
	if !filepath.IsAbs(args[1]) || strings.Contains(args[1], "://") {
		return fmt.Errorf("content root must be a local absolute path")
	}
	root, err := filepath.EvalSymlinks(args[1])
	if err != nil {
		return err
	}
	bundledContentOnly = true
	cacheDir, err := os.MkdirTemp("", "ryostore-bundled-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(cacheDir)
	cache := newSourceCache(root, "", cacheDir)
	ctx := context.Background()
	entries, _, err := loadProductRegistry(ctx, cache, "subshells", true)
	if err != nil {
		return err
	}
	if args[0] == "verify" {
		if len(args) != 2 {
			return fmt.Errorf("verify needs only content root")
		}
		files, parts := 0, 0
		for _, entry := range entries {
			m, err := loadProductManifest(ctx, cache, "subshells", entry)
			if err != nil {
				return err
			}
			for _, f := range m.Files {
				if _, err := fetchProductFile(ctx, cache, path.Join(entry.Path, f.Source), f.Size, f.SHA256); err != nil {
					return fmt.Errorf("%s: %w", entry.ID, err)
				}
				files++
			}
			parts += len(entry.Parts)
		}
		fmt.Printf("Verified %d releases, %d manifest files and %d listed parts\n", len(entries), files, parts)
		return nil
	}
	if args[0] != "install" || len(args) < 5 {
		return fmt.Errorf("invalid installation request")
	}
	if os.Getenv("RYOMARKET_PREVIEW") == "1" {
		return fmt.Errorf("installation disabled in preview")
	}
	id, version, hash := args[2], args[3], args[4]
	entry, err := findProductEntry(entries, id)
	if err != nil {
		return err
	}
	if entry.Version != version || entry.ManifestSHA256 != hash {
		return fmt.Errorf("catalogue and local payload disagree; refresh Ryostore")
	}
	// A caller selects actual registry parts, never a path or a shell command.
	for _, key := range args[5:] {
		if _, ok := entry.Parts[key]; !ok || key == partCore {
			return fmt.Errorf("unknown part %q", key)
		}
	}
	ctx = withProgress(ctx, newProgressReporter(os.Stderr))
	if err := newShellItemProvider("subshells", cache).InstallParts(ctx, id, args[5:]); err != nil {
		return err
	}
	reportProgressNow(ctx, "apply", 1, 1)
	return nil
}
