package desktopcatalog

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

func ContentRoot() (string, error) {
	if root := os.Getenv("RYOSTORE_CONTENT_ROOT"); root != "" {
		return verifyContentRoot(root)
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return contentRootForExecutable(exe)
}

func contentRootForExecutable(exe string) (string, error) {
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		resolved = exe
	}
	for _, candidate := range []string{resolved, exe} {
		for _, rel := range []string{"../share/ryostore", "../content"} {
			if root, err := verifyContentRoot(filepath.Join(filepath.Dir(candidate), rel)); err == nil {
				return root, nil
			}
		}
	}
	return "", fmt.Errorf("Ryostore content is not installed alongside the executable. Reinstall Ryostore using its package.")
}

func verifyContentRoot(root string) (string, error) {
	if !filepath.IsAbs(root) {
		return "", fmt.Errorf("invalid content directory")
	}
	data, err := os.ReadFile(filepath.Join(root, "subshells", "registry.json"))
	if err != nil {
		return "", fmt.Errorf("Ryostore content is unavailable: %w", err)
	}
	if !bytes.Equal(data, registry) {
		return "", fmt.Errorf("Ryostore catalogue and content versions differ")
	}
	return root, nil
}

func ArtworkPath(rel string) (string, error) {
	if !validPath(rel) {
		return "", fmt.Errorf("invalid media path")
	}
	root, err := ContentRoot()
	if err != nil {
		return "", err
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	file, err := filepath.EvalSymlinks(filepath.Join(base, filepath.FromSlash(rel)))
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(base, file)
	if err != nil || !filepath.IsLocal(relative) {
		return "", fmt.Errorf("media outside content root")
	}
	return file, nil
}

func InstallParts(e Entry) ([]string, error) {
	if e.Category == "fastfetch" {
		return nil, nil
	}
	if e.Part != "" {
		if _, ok := e.Release.Parts[e.Part]; !ok {
			return nil, fmt.Errorf("unknown component")
		}
		return []string{e.Part}, nil
	}
	if !e.Release.Metadata.ComponentsOnly {
		if _, ok := e.Release.Parts["desktop"]; ok {
			return []string{"desktop"}, nil
		}
		return nil, nil
	}
	var parts []string
	for key := range e.Release.Parts {
		if key != "desktop" && key != "core" {
			parts = append(parts, key)
		}
	}
	sort.Strings(parts)
	if len(parts) == 0 {
		return nil, fmt.Errorf("collection has no installable components")
	}
	return parts, nil
}

func Install(ctx context.Context, e Entry) error {
	if os.Getenv("RYOMARKET_PREVIEW") == "1" {
		return fmt.Errorf("Installation is disabled in the isolated preview. Open the normal Ryostore build to install.")
	}
	if e.Release.DownloadPaused {
		return fmt.Errorf("Downloads paused: %s", e.Release.DownloadPauseReason)
	}
	root, err := ContentRoot()
	if err != nil {
		return err
	}
	parts, err := InstallParts(e)
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	helper := os.Getenv("RYOSTORE_CONTENT_HELPER")
	if helper == "" {
		helper = filepath.Join(filepath.Dir(exe), "ryostore-content")
	}
	if !filepath.IsAbs(helper) {
		return fmt.Errorf("invalid content installer path")
	}
	command := "install"
	if e.Category == "fastfetch" {
		command = "install-fastfetch"
		data, err := os.ReadFile(filepath.Join(root, "fastfetch", "registry.json"))
		if err != nil || !bytes.Equal(data, fastfetchRegistry) {
			return fmt.Errorf("Fastfetch catalogue and content versions differ")
		}
	}
	args := []string{command, root, e.Release.ID, e.Release.Version, e.Release.ManifestSHA}
	args = append(args, parts...)
	cmd := exec.CommandContext(ctx, helper, args...)
	var out limitedOutput
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		message := out.errorMessage()
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("%s", message)
	}
	return nil
}

type limitedOutput struct{ data []byte }

func (b *limitedOutput) Write(p []byte) (int, error) {
	const limit = 32768
	b.data = append(b.data, p...)
	if len(b.data) > limit {
		b.data = append([]byte(nil), b.data[len(b.data)-limit:]...)
	}
	return len(p), nil
}
func (b *limitedOutput) errorMessage() string {
	lines := strings.Split(strings.TrimSpace(string(b.data)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" || json.Valid([]byte(line)) {
			continue
		}
		if msg, ok := strings.CutPrefix(line, "ryostore:"); ok {
			return strings.TrimSpace(msg)
		}
		return line
	}
	return ""
}
