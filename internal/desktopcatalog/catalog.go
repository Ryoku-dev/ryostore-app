package desktopcatalog

import (
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"sort"
	"strings"
)

//go:embed registry.json
var registry []byte

//go:embed revision.txt
var revision string

type Part struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
	Files int    `json:"files"`
}

type Release struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Version     string          `json:"version"`
	Author      string          `json:"author"`
	Summary     string          `json:"summary"`
	Description string          `json:"description"`
	Path        string          `json:"path"`
	Manifest    string          `json:"manifest"`
	ManifestSHA string          `json:"manifestSha256"`
	Preview     string          `json:"preview"`
	Screenshots []string        `json:"screenshots"`
	Parts       map[string]Part `json:"parts"`
	Metadata    struct {
		ComponentsOnly bool `json:"componentsOnly"`
	} `json:"metadata"`
	DownloadPaused      bool   `json:"downloadPaused"`
	DownloadPauseReason string `json:"downloadPauseReason"`
}

type Entry struct {
	Release  Release
	Part     string
	Category string
	Name     string
}

type Category struct{ ID, Label string }

var Categories = []Category{
	{"subshells", "Subshells"}, {"bar", "Bars"}, {"colorscheme", "Colour themes"},
	{"launcher", "App launchers"}, {"desktopWidgets", "Widgets"}, {"dock", "Docks"},
	{"settings", "Settings panels"}, {"notification", "Notifications"},
	{"preset", "Presets"}, {"lockscreen", "Lock screens"}, {"wallpaperPicker", "Wallpaper pickers"},
	{"sidebar", "Sidebars"}, {"osd", "On-screen displays"}, {"powerMenu", "Power menus"},
	{"clipboard", "Clipboard panels"}, {"recording", "Recording panels"}, {"overview", "Overviews"},
	{"polkit", "Authentication"}, {"cheatsheet", "Keybind guides"},
}

func Revision() string { return strings.TrimSpace(revision) }

func validPath(value string) bool {
	return value != "" && value != "." && !strings.ContainsAny(value, "\\:?#%") &&
		!strings.HasPrefix(value, "/") && path.Clean(value) == value &&
		!strings.HasPrefix(value, "../") && value != ".."
}

func digest(value string) bool {
	b, err := hex.DecodeString(value)
	return err == nil && len(b) == 32
}

func Load() ([]Entry, error) { return Parse(registry) }

func Parse(data []byte) ([]Entry, error) {
	var doc struct {
		Subshells []Release `json:"subshells"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if len(doc.Subshells) == 0 {
		return nil, fmt.Errorf("empty desktop catalogue")
	}
	seen := map[string]bool{}
	var entries []Entry
	for _, r := range doc.Subshells {
		if !validPath(r.ID) || strings.Contains(r.ID, "/") || r.Name == "" || r.Version == "" ||
			r.Path != "subshells/"+r.ID || !validPath(r.Manifest) || !digest(r.ManifestSHA) || seen[r.ID] {
			return nil, fmt.Errorf("invalid or duplicate release %q", r.ID)
		}
		seen[r.ID] = true
		entries = append(entries, Entry{Release: r, Category: "subshells", Name: r.Name})
		keys := make([]string, 0, len(r.Parts))
		for key := range r.Parts {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if !validPath(key) {
				return nil, fmt.Errorf("invalid part %q in %s", key, r.ID)
			}
			kind, _, _ := strings.Cut(key, "/")
			if kind == "desktop" || kind == "core" {
				continue
			}
			part := r.Parts[key]
			name := part.Name
			if name == "" {
				name = r.Name + " " + key
			}
			entries = append(entries, Entry{Release: r, Part: key, Category: kind, Name: name})
		}
	}
	return entries, nil
}

func (e Entry) ID() string { return e.Release.ID + ":" + e.Part }

func (e Entry) Artwork() []string {
	// The existing Glasspane preview is known to depict the wrong product.
	// Leave it blank until native captures are imported.
	if e.Release.ID == "glasspane" || e.Category == "colorscheme" || e.Category == "preset" {
		return nil
	}
	var urls []string
	seen := map[string]bool{}
	for _, name := range append([]string{e.Release.Preview}, e.Release.Screenshots...) {
		if !validPath(name) || seen[name] {
			continue
		}
		seen[name] = true
		urls = append(urls, "https://raw.githubusercontent.com/Ryoku-dev/ryostore-revamped/"+Revision()+"/"+e.Release.Path+"/"+strings.ReplaceAll(url.PathEscape(name), "%2F", "/"))
	}
	return urls
}

func Filter(entries []Entry, category, query string) []Entry {
	q := strings.ToLower(strings.TrimSpace(query))
	var out []Entry
	for _, e := range entries {
		if category != "" && e.Category != category {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(e.Name+" "+e.Release.Name+" "+e.Release.Summary+" "+e.Part), q) {
			continue
		}
		out = append(out, e)
	}
	return out
}
