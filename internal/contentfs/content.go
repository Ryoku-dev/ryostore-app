package contentfs

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const aliasFile = ".ryostore-aliases.json"

type aliasIndex struct {
	entries map[string]string
	err     error
}

var indexes sync.Map

func valid(rel string) bool {
	return rel != "." && rel != "" && filepath.IsLocal(rel) && filepath.Clean(rel) == rel && !strings.ContainsAny(rel, "\\:%")
}

func contained(root, rel string) (string, error) {
	if !valid(rel) || rel == aliasFile {
		return "", fmt.Errorf("invalid bundled path %q", rel)
	}
	file, err := filepath.EvalSymlinks(filepath.Join(root, rel))
	if err != nil {
		return "", err
	}
	within, err := filepath.Rel(root, file)
	if err != nil || !filepath.IsLocal(within) || within == "." {
		return "", fmt.Errorf("bundled path escapes content root")
	}
	info, err := os.Stat(file)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("bundled path is not a regular file")
	}
	return file, nil
}

func readIndex(root string) aliasIndex {
	name := filepath.Join(root, aliasFile)
	info, err := os.Lstat(name)
	if os.IsNotExist(err) {
		return aliasIndex{}
	}
	if err != nil {
		return aliasIndex{err: err}
	}
	if !info.Mode().IsRegular() || info.Size() > 4<<20 {
		return aliasIndex{err: fmt.Errorf("invalid bundled alias index")}
	}
	f, err := os.Open(name)
	if err != nil {
		return aliasIndex{err: err}
	}
	defer f.Close()
	var entries map[string]string
	decoder := json.NewDecoder(io.LimitReader(f, 4<<20))
	if err = decoder.Decode(&entries); err != nil {
		return aliasIndex{err: err}
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF || len(entries) > 50000 {
		return aliasIndex{err: fmt.Errorf("invalid bundled alias index")}
	}
	for from, to := range entries {
		if !valid(from) || !valid(to) || from == aliasFile || to == aliasFile || from == to || entries[to] != "" {
			return aliasIndex{err: fmt.Errorf("invalid bundled alias %q", from)}
		}
	}
	return aliasIndex{entries: entries}
}

// Resolve reads a regular content path or a single exact-byte alias in a
// compact native package. The original checkout and Nix packages need no index.
func Resolve(root, rel string) (string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	rel = filepath.FromSlash(rel)
	file, err := contained(root, rel)
	if err == nil || !os.IsNotExist(err) {
		return file, err
	}
	value, ok := indexes.Load(root)
	if !ok {
		value, _ = indexes.LoadOrStore(root, readIndex(root))
	}
	index := value.(aliasIndex)
	if index.err != nil {
		return "", index.err
	}
	target := index.entries[rel]
	if target == "" {
		return "", err
	}
	return contained(root, target)
}

func ReadFile(root, rel string) ([]byte, error) {
	name, err := Resolve(root, rel)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(name)
}
