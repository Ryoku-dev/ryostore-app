// Package legacy carries what the store app wrote under its old name,
// ryomarket, over to ryostore-app: its settings, the portable applications it
// installed and their launchers. It runs at start and does nothing once there
// is nothing left to move.
package legacy

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	oldName = "ryomarket"
	newName = "ryostore-app"
)

// Migrate moves the old directories under the user's XDG state, data and cache
// homes.
func Migrate() {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	MigrateIn(
		base("XDG_STATE_HOME", home, ".local", "state"),
		base("XDG_DATA_HOME", home, ".local", "share"),
		base("XDG_CACHE_HOME", home, ".cache"),
	)
}

func base(env, home string, fallback ...string) string {
	if value := os.Getenv(env); value != "" {
		return value
	}
	if home == "" {
		return ""
	}
	return filepath.Join(append([]string{home}, fallback...)...)
}

// MigrateIn is Migrate with the three homes given.
func MigrateIn(state, data, cache string) {
	for _, root := range []string{state, data, cache} {
		if root != "" {
			merge(filepath.Join(root, oldName), filepath.Join(root, newName))
		}
	}
	if data != "" {
		launchers(filepath.Join(data, "applications"))
	}
}

// merge moves from into to. Whatever already exists in to stays as it is, so a
// window that was started under the new name first loses nothing either way.
func merge(from, to string) {
	info, err := os.Lstat(from)
	if err != nil || !info.IsDir() {
		return
	}
	if _, err := os.Lstat(to); os.IsNotExist(err) {
		if os.MkdirAll(filepath.Dir(to), 0o700) == nil && os.Rename(from, to) == nil {
			return
		}
	}
	entries, err := os.ReadDir(from)
	if err != nil {
		return
	}
	if os.MkdirAll(to, 0o700) != nil {
		return
	}
	for _, entry := range entries {
		source, target := filepath.Join(from, entry.Name()), filepath.Join(to, entry.Name())
		if _, err := os.Lstat(target); os.IsNotExist(err) {
			_ = os.Rename(source, target)
		} else if entry.IsDir() {
			merge(source, target)
		}
	}
	_ = os.Remove(from)
}

// launchers renames the menu entries of portable applications and points
// them at the moved files.
func launchers(dir string) {
	old, err := filepath.Glob(filepath.Join(dir, oldName+"-*.desktop"))
	if err != nil {
		return
	}
	for _, path := range old {
		target := filepath.Join(dir, newName+strings.TrimPrefix(filepath.Base(path), oldName))
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if _, err := os.Lstat(target); err == nil {
			_ = os.Remove(path)
			continue
		}
		text := strings.ReplaceAll(string(data), "/"+oldName+"/", "/"+newName+"/")
		if os.WriteFile(target, []byte(text), 0o644) == nil {
			_ = os.Remove(path)
		}
	}
}
