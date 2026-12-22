package catalog

import (
	"slices"
	"strings"

	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

// How words find a program, and how a package manager's package is recognised
// as a program the catalogue knows.

// filler are the words people put around what they look for.
var filler = map[string]bool{"a": true, "an": true, "the": true, "for": true, "to": true, "of": true, "and": true, "my": true, "app": true, "apps": true, "program": true, "programs": true, "software": true, "tool": true, "tools": true, "best": true, "free": true, "linux": true}

// QueryWords are the words of a search that say something, without the ending
// that tells many from one.
func QueryWords(query string) []string {
	all := strings.Fields(strings.ToLower(query))
	var out []string
	for _, word := range all {
		if !filler[word] {
			out = append(out, singular(word))
		}
	}
	if len(out) == 0 {
		return all
	}
	return out
}

func singular(word string) string {
	if len(word) > 4 && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") {
		return word[:len(word)-1]
	}
	return word
}

// Score is how well a program answers a search, 0 when it does not. names are
// everything it is called, its own name first, short what it says about itself in a line.
func Score(query string, words, names []string, short, long string) int {
	best := 0
	for i, name := range names {
		name = strings.ToLower(name)
		at := strings.Index(name, query)
		if at < 0 {
			continue
		}
		whole := at+len(query) == len(name) || !alnum(name[at+len(query)])
		switch {
		case name == query && i == 0:
			return 1000
		case at == 0 && whole:
			best = max(best, 800)
		case at == 0:
			best = max(best, 700)
		case !alnum(name[at-1]) && whole:
			best = max(best, 750)
		case !alnum(name[at-1]):
			best = max(best, 650)
		default:
			best = max(best, 500)
		}
	}
	short = strings.ToLower(strings.Join(names, " ") + " " + short)
	near, far := true, true
	for _, word := range words {
		if !startsWord(short, word) {
			near = false
			if !strings.Contains(short, word) && !strings.Contains(long, word) {
				far = false
			}
		}
	}
	switch {
	case near:
		return max(best, 400)
	case far:
		return max(best, 100)
	}
	return best
}

// ScoreApp is Score for an app of the catalogue.
func ScoreApp(query string, words []string, app model.Application) int {
	return Score(query, words, namesOf(app), strings.Join(slices.Concat([]string{app.Summary}, app.Keywords, app.Categories), " "), strings.ToLower(app.Description))
}

func alnum(c byte) bool { return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c >= 0x80 }

func startsWord(text, word string) bool {
	for from := 0; ; {
		at := strings.Index(text[from:], word)
		if at < 0 {
			return false
		}
		if at += from; at == 0 || !alnum(text[at-1]) {
			return true
		}
		from = at + 1
	}
}

// namesOf are what an app is called: its name, and the last word of its
// Flathub ID, which is how people know the GNU Image Manipulation Program.
func namesOf(app model.Application) []string {
	names := []string{app.Name}
	if id := flathubID(app); id != "" {
		if last := id[strings.LastIndexByte(id, '.')+1:]; !vague[strings.ToLower(last)] {
			names = append(names, last)
		}
	}
	return names
}

// textOf is everything a search looks through.
func textOf(app model.Application) string {
	return app.SearchText() + " " + strings.ToLower(strings.Join(namesOf(app)[1:], " "))
}

// vague are endings of an ID that name no program, or name another one: pass
// and toolbox are programs of their own.
var vague = map[string]bool{"app": true, "desktop": true, "client": true, "studio": true, "browser": true, "launcher": true, "linux": true, "gui": true, "code": true, "pass": true, "toolbox": true, "terminal": true}

func flathubID(app model.Application) string {
	for _, variants := range app.Variants {
		for _, v := range variants {
			if v.Kind == model.ProviderFlatpak {
				return v.Package
			}
		}
	}
	return ""
}

// PackageNames are what a system may call the package of an app, likeliest first.
func PackageNames(app model.Application) []string {
	dashed := strings.Join(strings.FieldsFunc(strings.ToLower(app.Name), func(r rune) bool { return r < 0x80 && !alnum(byte(r)) }), "-")
	names := []string{dashed}
	for _, variants := range app.Variants {
		for _, v := range variants {
			switch v.Kind {
			case model.ProviderPacman, model.ProviderDNF, model.ProviderXBPS, model.ProviderNixProfile:
				names = append(names, v.Package)
			}
		}
	}
	slices.Sort(names[1:])
	if id := strings.Split(flathubID(app), "."); len(id) >= 3 {
		maker, last := strings.ToLower(id[1]), strings.ToLower(id[len(id)-1])
		if !vague[last] {
			names = append(names, last)
		}
		names = append(names, maker+"-"+dashed, maker+"-"+last)
	}
	return uniqueStrings(names)
}

// PackageBase is a package's name without the ending that says how it was built.
func PackageBase(name string) string {
	for _, end := range []string{"-bin", "-git", "-appimage", "-fresh", "-still"} {
		if base, ok := strings.CutSuffix(name, end); ok && base != "" {
			return base
		}
	}
	return name
}

// SamePackage reports whether a system's package is this app. An equal name is
// not enough: pacman's element, notion, tesseract and boxes are other programs
// than Flathub's. What they say about themselves has to share a word as well.
func SamePackage(app model.Application, name, description string) bool {
	want := identityName(PackageBase(name))
	if want == "" || !slices.ContainsFunc(PackageNames(app), func(n string) bool { return identityName(n) == want }) {
		return false
	}
	for _, variants := range app.Variants {
		for _, v := range variants {
			if v.Package == name && (v.Kind == model.ProviderPacman || v.Kind == model.ProviderDNF || v.Kind == model.ProviderXBPS) {
				return true
			}
		}
	}
	own := telling(app.Name + " " + name)
	// how it begins says what it is; a long story has a word in common with anything
	start := app.Description[:min(len(app.Description), 240)]
	mine := telling(strings.Join(slices.Concat([]string{app.Summary, start}, app.Keywords, app.Categories), " "))
	other := false
	for word := range telling(description) {
		if own[word] {
			continue
		}
		if mine[word] {
			return true
		}
		other = true
	}
	// a line that only repeats the name says nothing against it
	return !other && description != ""
}

// common words are in the description of anything.
var common = func() map[string]bool {
	out := map[string]bool{}
	for _, word := range strings.Fields("the and for with that this your from more into other which will have has can are not all its any but you via using use used based simple easy fast free open source high low new most many support supports provide provides application applications program tool tools utility linux gnome desktop client user users written graphical interface collection files file information library system unofficial official package") {
		out[stem(word)] = true
	}
	return out
}()

func stem(word string) string { return word[:min(5, len(word))] }

// telling are the stems of the words that set one description apart.
func telling(text string) map[string]bool {
	out := map[string]bool{}
	for _, word := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return r < 0x80 && !alnum(byte(r)) }) {
		if len(word) >= 3 && !common[stem(word)] {
			out[stem(word)] = true
		}
	}
	return out
}

// MayBePackage is whether an app goes by a package's name, before what the two
// say about themselves is compared.
func (c *Catalog) MayBePackage(name string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.byAlias[identityName(PackageBase(name))]) > 0
}

// ByPackage is the app that a system's package is, if the catalogue knows it.
func (c *Catalog) ByPackage(name, description string) (model.Application, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	want := identityName(PackageBase(name))
	var found model.Application
	hits := 0
	for index := range c.byAlias[want] {
		if app := c.apps[index]; app.Ecosystem == nil && SamePackage(app, name, description) {
			if hits++; hits == 1 || identityName(app.Name) == want {
				found = app
			}
		}
	}
	return found, hits > 0
}

// Near is the app whose name is a slip or two away from what was typed.
func (c *Catalog) Near(query string, include func(model.Application) bool) (near model.Application, ok bool) {
	query = strings.ToLower(strings.TrimSpace(query))
	if len(query) < 4 {
		return near, false
	}
	limit := 1 + min(1, len(query)/8)
	c.mu.RLock()
	defer c.mu.RUnlock()
	best := limit + 1
	for i, candidate := range c.searchName {
		if d := len(candidate) - len(query); d > limit || -d > limit || flathubID(c.apps[i]) == "" {
			continue
		}
		if d := slips(query, candidate, best); d < best && include(c.apps[i]) {
			best, near, ok = d, c.apps[i], true
		}
	}
	return near, ok
}

// slips counts the letters missed, added, mistaken or swapped between two words.
func slips(a, b string, limit int) int {
	before, last, row := make([]int, len(b)+1), make([]int, len(b)+1), make([]int, len(b)+1)
	for j := range last {
		last[j] = j
	}
	for i := 1; i <= len(a); i++ {
		row[0] = i
		least := i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			row[j] = min(last[j]+1, row[j-1]+1, last[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				row[j] = min(row[j], before[j-2]+1)
			}
			least = min(least, row[j])
		}
		if least >= limit {
			return least
		}
		before, last, row = last, row, before
	}
	return last[len(b)]
}
