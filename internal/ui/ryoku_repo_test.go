package ui

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/input"

	"github.com/Ryoku-dev/ryostore-app/internal/catalog"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
	"github.com/Ryoku-dev/ryostore-app/internal/service"
	"github.com/Ryoku-dev/ryostore-app/internal/state"
)

// A page is long: hero, about, the buttons, the other sources, the facts.
var pageSize = image.Pt(1280, 2000)

// ryokuMachine is a computer of one distribution. Its package managers are stand-ins on
// the path, what it holds is a list of names in a file, and the store's steps are
// recorded instead of run. Nothing here reads the machine the tests run on, and no real
// pacman, dnf, xbps or pkexec is ever asked.
type ryokuMachine struct {
	a      *App
	dir    string
	holds  string // the distribution's own manager
	own    string // a Nix profile of its own
	needed string // names the desktop depends on, so a removal is refused
	mu     sync.Mutex
	calls  []string
}

// ryokuHost is such a machine: Ryoku's repository is there, the "Ryoku apps" choice is
// on, nix says whether Nix is installed too, and has names what it already holds.
func ryokuHost(t *testing.T, distro model.Distro, nix bool, has ...string) *ryokuMachine {
	t.Helper()
	// the test machine may or may not be a Ryoku desktop: decide it here
	was := catalog.RepositoryPresent
	catalog.RepositoryPresent = func() bool { return true }
	t.Cleanup(func() { catalog.RepositoryPresent = was })
	a := storefrontFixture(t)
	a.selected, a.host.Distro = distro, distro
	a.checking = map[string]bool{} // this fixture is built by hand, not by New
	// an explicit choice, so that a turn of Nix does not switch Ryoku apps on
	a.state.Data.Sources = &state.SourceChoices{Apps: true, Nix: nix}
	a.state.Data.SourcesExplicit = true
	m := &ryokuMachine{a: a, dir: t.TempDir()}
	m.holds, m.own, m.needed = m.file("holds"), m.file("profile"), m.file("needed")
	for _, list := range []string{m.holds, m.own, m.needed} {
		if err := os.WriteFile(list, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m.stand(t, nix)
	// a launcher entry, so a page can offer Open
	applications := filepath.Join(m.dir, "share", "applications")
	if err := os.MkdirAll(applications, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ryotunes", "ryomanager"} {
		entry := "[Desktop Entry]\nType=Application\nName=" + name + "\nExec=" + name + "\nTerminal=false\n"
		if err := os.WriteFile(filepath.Join(applications, name+".desktop"), []byte(entry), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("XDG_DATA_HOME", filepath.Join(m.dir, "share"))
	// only the stand-ins are on the path, so a manager that is not there is not there
	t.Setenv("PATH", m.dir)
	a.service.Runner = m
	m.put(m.holds, has...)
	return m
}

func (m *ryokuMachine) file(name string) string { return filepath.Join(m.dir, name) }

func quote(s string) string { return fmt.Sprintf("%q", s) }

// stand writes the managers. Each answers the questions the store asks about the list of
// names it is pointed at, and changes nothing: a transaction is the store's runner below.
func (m *ryokuMachine) stand(t *testing.T, nix bool) {
	list := func(path string) string {
		return "#!/bin/sh\nLIST=" + quote(path) + "\n" +
			"has() { while read -r p; do [ \"$p\" = \"$1\" ] && return 0; done < \"$LIST\"; return 1; }\n"
	}
	scripts := map[string]string{
		// pacman -Q asks whether a package is here, -Qu whether it is behind
		"pacman": list(m.holds) + "case \"$1\" in\n-Qu) exit 0 ;;\n-Q) has \"$2\"; exit ;;\nesac\nexit 0\n",
		"rpm":    list(m.holds) + "case \"$1\" in\n-q) has \"$2\"; exit ;;\nesac\nexit 0\n",
		// dnf weighs a removal before it and says who would go along, in the shape dnf5
		// prints: the column line, the rows, and the abort that signs a whole answer.
		"dnf": list(m.holds) + `case "$1 $2" in
"remove --assumeno")
 dep=''
 while read -r p d; do [ "$p" = "$3" ] && dep="$d"; done < ` + quote(m.needed) + `
 has "$3" || { printf 'No packages to remove\n'; exit 0; }
 printf 'Package Arch Version Repository Size\nRemoving:\n %s x86_64 1-1 @System 1M\n' "$3"
 n=1
 if [ -n "$dep" ]; then printf 'Removing dependent packages:\n %s x86_64 1-1 @System 1M\n' "$dep"; n=2; fi
 printf '\nTransaction Summary:\n Removing:          %s packages\n\nOperation aborted by the user.\n' "$n"
 exit 1 ;;
esac
exit 0
`,
		"xbps-query":    list(m.holds) + "has \"$3\"\n",
		"xbps-install":  list(m.holds) + "case \"$1\" in\n-M*) exit 1 ;;\nesac\nexit 0\n",
		"xbps-remove":   "#!/bin/sh\nexit 0\n",
		"flatpak":       "#!/bin/sh\nexit 1\n",
		"packagekit-cv": "#!/bin/sh\nexit 1\n",
		"gpk":           "#!/bin/sh\nexit 1\n",
		"gapplication":  "#!/bin/sh\nexit 1\n",
		"gio":           "#!/bin/sh\necho \"$@\" >> " + quote(m.file("launched")) + "\nexit 0\n",
	}
	if nix {
		scripts["nix"] = list(m.own) + "case \"$*\" in\n*\"profile list\"*) printf '{\"elements\":{'\n" +
			" s=''\n while read -r p; do printf '%s\"%s\":{\"active\":true,\"attrPath\":\"nixpkgs#%s\"}' \"$s\" \"$p\" \"$p\"; s=,; done < \"$LIST\"\n" +
			" printf '}}\\n' ;;\nesac\nexit 0\n"
	}
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(m.dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func (m *ryokuMachine) names(path string) []string {
	raw, _ := os.ReadFile(path)
	return strings.Fields(string(raw))
}

// put and take move a name on and off a list, the way a transaction does.
func (m *ryokuMachine) put(path string, names ...string) {
	got := m.names(path)
	for _, n := range names {
		if !slices.Contains(got, n) {
			got = append(got, n)
		}
	}
	if err := os.WriteFile(path, []byte(strings.Join(got, "\n")+"\n"), 0o644); err != nil {
		panic(err)
	}
}

func (m *ryokuMachine) take(path, name string) {
	got := slices.DeleteFunc(m.names(path), func(p string) bool { return p == name })
	if err := os.WriteFile(path, []byte(strings.Join(got, "\n")+"\n"), 0o644); err != nil {
		panic(err)
	}
}

func (m *ryokuMachine) held() []string { return m.names(m.holds) }

// needs says the desktop depends on these packages, so taking one away is refused.
func (m *ryokuMachine) needs(names ...string) {
	f, err := os.OpenFile(m.needed, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	for _, n := range names {
		if _, err := fmt.Fprintln(f, n, "ryoku-desktop"); err != nil {
			panic(err)
		}
	}
}

// Run is the manager for a step of a job: it records the command and moves the list of
// names, and it refuses a removal the desktop would not survive.
func (m *ryokuMachine) Run(_ context.Context, step provider.Step) ([]byte, error) {
	line := strings.Join(append([]string{step.Executable}, step.Args...), " ")
	m.mu.Lock()
	m.calls = append(m.calls, line)
	m.mu.Unlock()
	list, name := m.holds, step.Args[len(step.Args)-1]
	if step.Executable == "nix" {
		list = m.own
		if at := strings.LastIndexByte(name, '#'); at >= 0 {
			name = name[at+1:]
		}
	}
	if !removal(line) {
		m.put(list, name)
		return []byte(line + "\n"), nil
	}
	if others := m.neededBy(name); others != "" {
		out := "error: failed to prepare transaction (could not satisfy dependencies)\n" +
			":: removing " + name + " breaks dependency '" + name + "' required by " + others + "\n"
		return []byte(out), fmt.Errorf("%s: exit status 1", step.Title)
	}
	m.take(list, name)
	return []byte(line + "\n"), nil
}

func removal(line string) bool {
	return strings.Contains(line, " remove") || strings.Contains(line, "-Rns") || strings.Contains(line, "-Ry ")
}

func (m *ryokuMachine) neededBy(name string) string {
	var who []string
	for _, line := range strings.Split(readOrEmpty(m.needed), "\n") {
		if pkg, other, ok := strings.Cut(line, " "); ok && pkg == name {
			who = append(who, other)
		}
	}
	return strings.Join(who, ", ")
}

func readOrEmpty(path string) string {
	raw, _ := os.ReadFile(path)
	return string(raw)
}

func (m *ryokuMachine) ran() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return strings.Join(m.calls, "\n")
}

func (m *ryokuMachine) app(t *testing.T, id string) model.Application {
	t.Helper()
	item, ok := m.a.catalog.App(id)
	if !ok {
		t.Fatalf("%s is not in the store's list", id)
	}
	return item
}

// at is where the variant of that kind sits in this distribution's list.
func (m *ryokuMachine) at(t *testing.T, item model.Application, kind model.ProviderKind) int {
	t.Helper()
	at := slices.IndexFunc(item.Variants[m.a.selected], func(v model.Variant) bool { return v.Kind == kind })
	if at < 0 {
		t.Fatalf("%s has no %s variant on %s", item.ID, kind, m.a.selected)
	}
	return at
}

// on moves the machine to another distribution, as the store does when it is told which
// system it runs on: what it knew of the last one goes with it.
func (m *ryokuMachine) on(t *testing.T, distro model.Distro) {
	t.Helper()
	m.a.selected, m.a.host.Distro = distro, distro
	clear(m.a.variantSelection)
	m.a.installed, m.a.installedIDs = nil, nil
	m.a.asking.Dialog.Open = false
	m.a.jobs = nil
	m.mu.Lock()
	m.calls = nil
	m.mu.Unlock()
	for _, file := range []string{m.holds, m.own, m.needed} {
		if err := os.WriteFile(file, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// the machine's answer of what is here is kept per app, so the last distro's install
	// would still show as Open until the next check; look once, now, before any page opens
	ctx := context.Background()
	for _, app := range catalog.RyokuApplications() {
		m.a.service.DetectInstalled(ctx, app, distro)
	}
	m.a.refreshVisibleInstalledIDs()
}

// page opens an app's page once its own check of the machine has come back, and draws it.
func (m *ryokuMachine) page(t *testing.T, id string) (model.Application, *storeWindow) {
	t.Helper()
	return m.pageAt(t, id, pageSize.Y)
}

// pageAt draws the page tall enough to reach the sources listed under it.
func (m *ryokuMachine) pageAt(t *testing.T, id string, high int) (model.Application, *storeWindow) {
	t.Helper()
	item := m.app(t, id)
	m.a.navigate(viewBrowse)
	m.a.openDetail(item)
	if m.a.selectedID != item.ID {
		t.Fatalf("%s: the store will not open its page, the machine holds %v", id, m.held())
	}
	m.rest(t, item.ID)
	return item, newStoreWindow(m.a, image.Pt(pageSize.X, high))
}

// scan reads what the managers hold, the way the store does when it starts, so the cards
// and the Installed page know about a package a terminal put there.
func (m *ryokuMachine) scan(t *testing.T) []service.Installed {
	t.Helper()
	m.a.installed = m.a.service.ScanInstalled(context.Background(), m.a.host.Distro)
	m.a.refreshVisibleInstalledIDs()
	return m.a.installed
}

// rest waits for the check a page starts of its own accord.
func (m *ryokuMachine) rest(t *testing.T, id string) {
	t.Helper()
	for range 400 {
		if !m.a.isChecking(id) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the store's check of what is installed never came back")
}

// agree presses the page's own word, then the same word on the question it asks, and
// waits for the one job that follows.
func (m *ryokuMachine) agree(t *testing.T, w *storeWindow, word string) *job {
	t.Helper()
	w.pressLive(t, word)
	if !m.a.asking.Dialog.Open || len(m.a.jobs) != 0 {
		t.Fatalf("%s has to ask before it runs a step", word)
	}
	w.pressLive(t, word)
	if len(m.a.jobs) != 1 {
		t.Fatalf("agreeing to %s started %d jobs", word, len(m.a.jobs))
	}
	j := m.a.jobs[0]
	m.a.settle(t, j)
	w.frames()
	return j
}

// shown is the variant the page uses: a source chosen on it stays, otherwise the store
// follows what its check of the machine found.
func (m *ryokuMachine) shown(t *testing.T, item model.Application) int {
	t.Helper()
	if at, ok := m.a.variantSelection[item.ID]; ok {
		return at
	}
	return m.a.preferredVariant(item)
}

// installedPage checks what a page says about an app the machine already holds: it is
// open, it has a living Remove, and no install is offered beside it.
func (m *ryokuMachine) installedPage(t *testing.T, id string) (model.Application, *storeWindow, int) {
	t.Helper()
	m.scan(t)
	item, w := m.page(t, id)
	at := m.shown(t, item)
	if at < 0 || at >= len(item.Variants[m.a.selected]) {
		t.Fatalf("%s: the page opens on variant %d", id, at)
	}
	if !w.live("Remove") {
		t.Errorf("%s on %s: no Remove for an app that is here: %s", id, m.a.selected, w.labels())
	}
	if w.live("Install") {
		t.Errorf("%s on %s: a second install is offered as the main button: %s", id, m.a.selected, w.labels())
	}
	if !w.live("Open") {
		t.Errorf("%s on %s: no Open for an app that is here: %s", id, m.a.selected, w.labels())
	}
	if !m.a.appHere(item) {
		t.Errorf("%s: the card of an app that is here does not say so", id)
	}
	return item, w, at
}

// launched checks the desktop's launcher was asked for this app's entry.
func (m *ryokuMachine) launched(t *testing.T, w *storeWindow, name string) {
	t.Helper()
	for range 60 {
		if strings.Contains(readOrEmpty(m.file("launched")), name+".desktop") {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Errorf("nothing was launched; the page said: %s", w.labels())
}

// says is the word a node answers to. A source card carries its explanation after its
// name, with a full stop between, and only the name is worth pressing on.
func says(got, want string) bool {
	return got == want || strings.HasPrefix(got, want+". ")
}

// live is a word the page can be pressed on: a grey plaque may say the same words and
// be for nothing.
func (w *storeWindow) live(label string) bool {
	var walk func(input.SemanticNode, image.Rectangle) bool
	walk = func(node input.SemanticNode, seen image.Rectangle) bool {
		seen = seen.Intersect(node.Desc.Bounds)
		if says(node.Desc.Label, label) && node.Desc.Gestures&input.ClickGesture != 0 && !node.Desc.Disabled && !seen.Empty() {
			return true
		}
		for _, child := range node.Children {
			if walk(child, seen) {
				return true
			}
		}
		return false
	}
	return walk(w.router.AppendSemantics(nil)[0], image.Rectangle{Max: w.size})
}

// pressLive is w.click for a word the page may also wear as a dead plaque, and it takes
// the topmost one: a question over the page asks with the page's own word.
func (w *storeWindow) pressLive(t *testing.T, label string) {
	t.Helper()
	var hit image.Rectangle
	var walk func(input.SemanticNode, image.Rectangle)
	walk = func(node input.SemanticNode, seen image.Rectangle) {
		seen = seen.Intersect(node.Desc.Bounds)
		if says(node.Desc.Label, label) && node.Desc.Gestures&input.ClickGesture != 0 && !node.Desc.Disabled && !seen.Empty() {
			hit = seen
		}
		for _, child := range node.Children {
			walk(child, seen)
		}
	}
	walk(w.router.AppendSemantics(nil)[0], image.Rectangle{Max: w.size})
	if hit.Empty() {
		t.Fatalf("nothing living called %q to press; the page said: %s", label, w.labels())
	}
	w.clickAt(hit.Min.Add(hit.Size().Div(2)))
}

var four = []model.Distro{model.DistroArch, model.DistroCachyOS, model.DistroFedora, model.DistroVoid}

// Ryoku's own applications follow the "Ryoku apps" source choice through the desktop's
// repository, as the Hyperion flake variant already does. No other package of that
// manager borrows the choice.
func TestRyokuAppsFromTheRepositoryFollowTheChoice(t *testing.T) {
	kinds := map[model.Distro]model.ProviderKind{
		model.DistroArch: model.ProviderPacman, model.DistroCachyOS: model.ProviderPacman,
		model.DistroFedora: model.ProviderDNF, model.DistroVoid: model.ProviderXBPS,
	}
	for _, distro := range four {
		kind := kinds[distro]
		m := ryokuHost(t, distro, false)
		a := m.a
		item := m.app(t, "ryoku:ryotunes")
		repo := item.Variants[distro][m.at(t, item, kind)]
		if repo.Channel != "ryoku" || !repo.Official {
			t.Fatalf("%s: %v is not Ryoku's repository variant", distro, repo)
		}
		if !a.variantEnabled(repo) || !a.methodAvailable(repo) {
			t.Errorf("%s: the repository variant is shut with the choice on", distro)
		}
		// the flake variant of the same app is allowed by the same choice
		flake := model.Variant{Kind: kind, Package: "other", Official: true, FlakeRef: catalog.HyperionAppsFlake}
		if !a.variantEnabled(flake) {
			t.Errorf("%s: the Hyperion flake variant lost its allowance", distro)
		}
		for _, other := range []model.Variant{
			{Kind: kind, Package: "other"},
			{Kind: kind, Package: "other", Official: true},
			{Kind: kind, Package: "other", Channel: "ryoku"},
			{Kind: kind, Package: "other", Channel: "someone", Official: true},
		} {
			if a.variantEnabled(other) {
				t.Errorf("%s: %v was let in by the choice", distro, other)
			}
		}
		// the choice off shuts the repository variant, whatever else is on
		a.state.Data.Sources = &state.SourceChoices{Nix: true, Flatpak: true}
		if a.variantEnabled(repo) || a.methodAvailable(repo) {
			t.Errorf("%s: a choice that is off still lets %v through", distro, repo)
		}
	}
}

// On Arch, CachyOS, Fedora and Void without Nix the page of a Ryoku app has an Install
// that runs that computer's own manager.
func TestAnAppsPageWithoutNixInstallsFromTheRepository(t *testing.T) {
	m := ryokuHost(t, model.DistroArch, false)
	for _, want := range []struct {
		distro model.Distro
		step   string
	}{
		{model.DistroArch, "pacman -S --needed --noconfirm ryotunes"},
		{model.DistroCachyOS, "pacman -S --needed --noconfirm ryotunes"},
		{model.DistroFedora, "dnf install -y ryotunes"},
		{model.DistroVoid, "xbps-install -Sy ryotunes"},
	} {
		t.Run(string(want.distro), func(t *testing.T) {
			m.on(t, want.distro)
			item, w := m.page(t, "ryoku:ryotunes")
			if got := m.shown(t, item); !m.a.methodAvailable(item.Variants[want.distro][got]) {
				t.Errorf("the page opens on a source that cannot be used: %d", got)
			}
			if !w.live("Install") {
				t.Fatalf("no living Install on the page of an app that is not here: %s", w.labels())
			}
			for _, gone := range []string{"No source you turned on", "This needs Nix", "cannot use this source"} {
				if strings.Contains(w.labels(), gone) {
					t.Errorf("the page turns the app away with %q", gone)
				}
			}
			j := m.agree(t, w, "Install")
			if err := j.err; err != nil {
				t.Fatalf("the install failed: %v", err)
			}
			if got := m.ran(); !strings.Contains(got, want.step) {
				t.Errorf("the machine ran:\n%s\nwant %q", got, want.step)
			}
			if !slices.Contains(m.held(), "ryotunes") {
				t.Errorf("ryotunes is not on the machine afterwards: %v", m.held())
			}
		})
	}
}

// Where Nix is there as well, the page starts at the repository and leaves Nix to be
// chosen.
func TestTheRepositoryComesFirstAndNixStaysAChoice(t *testing.T) {
	m := ryokuHost(t, model.DistroArch, true)
	item, w := m.pageAt(t, "ryoku:ryotunes", 3000)
	repo, nix := m.at(t, item, model.ProviderPacman), m.at(t, item, model.ProviderNixProfile)
	if repo != 0 {
		t.Fatalf("the repository variant sits at %d, not first", repo)
	}
	if got := m.shown(t, item); got != repo {
		t.Errorf("the page opens on variant %d, want the repository at %d", got, repo)
	}
	said := w.labels()
	for _, words := range []string{"Ryoku's repository", "Nixpkgs"} {
		if !strings.Contains(said, words) {
			t.Errorf("the page does not name %q among its sources: %s", words, said)
		}
	}
	// the other source can still be taken, and runs its own manager
	w.pressLive(t, "Nixpkgs")
	if got := m.shown(t, item); got != nix {
		t.Fatalf("choosing Nix left the page on variant %d", got)
	}
	m.agree(t, w, "Install")
	if got := m.ran(); !strings.Contains(got, "profile add") || !strings.Contains(got, catalog.HyperionAppsFlake+"#ryotunes") {
		t.Errorf("the Nix choice ran:\n%s", got)
	}
	// and back to the repository, which the page offers again
	w.pressLive(t, "Ryoku's repository")
	if got := m.shown(t, item); got != repo {
		t.Errorf("choosing the repository left the page on variant %d", got)
	}
}

// The card of Ryoku's own package keeps one translated title on every system, and no
// page of a Ryoku app shows the package manager's own label.
func TestTheRepositoryCardIsNamedForRyokuEverywhere(t *testing.T) {
	m := ryokuHost(t, model.DistroArch, true)
	for _, distro := range []model.Distro{model.DistroArch, model.DistroFedora, model.DistroVoid} {
		t.Run(string(distro), func(t *testing.T) {
			m.on(t, distro)
			_, w := m.pageAt(t, "ryoku:ryotunes", 3000)
			page := w.labels()
			m.put(m.holds, "ryotunes")
			m.scan(t)
			m.a.navigate(viewInstalled)
			installed := newStoreWindow(m.a, pageSize)
			installed.frames()
			library := installed.labels()
			if !strings.Contains(page, "Ryoku's repository") {
				t.Errorf("the page does not name Ryoku's repository: %s", page)
			}
			if !strings.Contains(library, "Ryoku's repository · Installed") {
				t.Errorf("the installed row does not name Ryoku's repository: %s", library)
			}
			for _, own := range []string{"Native repository", "Fedora repository", "Void repository"} {
				if strings.Contains(page, own) || strings.Contains(library, own) {
					t.Errorf("the manager's own label %q is still shown\npage: %s\ninstalled: %s", own, page, library)
				}
			}
		})
	}
}

// With "Ryoku apps" off the repository is offered to no one: no usable source, no page,
// and no card to get it from.
func TestRyokuAppsOffOffersTheRepositoryToNoOne(t *testing.T) {
	for _, distro := range four {
		m := ryokuHost(t, distro, false, "ryotunes")
		a, item := m.a, m.app(t, "ryoku:ryotunes")
		// off, and Nix on so that no guess about the machine can switch it back
		a.state.Data.Sources = &state.SourceChoices{Nix: true, Flatpak: true}
		repo := item.Variants[distro][0]
		if repo.Channel != "ryoku" {
			t.Fatalf("%s: %v is not the repository variant", distro, repo)
		}
		if a.variantEnabled(repo) || a.methodAvailable(repo) {
			t.Errorf("%s: a source nobody turned on is still usable", distro)
		}
		if a.softwareVisible(item) {
			t.Errorf("%s: the app is still to be browsed", distro)
		}
		a.navigate(viewBrowse)
		a.openDetail(item)
		if a.selectedID != "" {
			t.Errorf("%s: its page opened anyway", distro)
		}
	}
	m := ryokuHost(t, model.DistroArch, false)
	a, item := m.a, m.app(t, "ryoku:ryotunes")
	a.state.Data.Sources = &state.SourceChoices{Nix: true, Flatpak: true}
	a.navigate(viewDiscover)
	a.query.SetText("ryotunes")
	w := newStoreWindow(a, image.Pt(1280, 900))
	if w.live("Get") {
		t.Errorf("a card still offers to get it: %s", w.labels())
	}
	if strings.Contains(w.labels(), item.Name) {
		t.Errorf("the app is still listed to browse: %s", w.labels())
	}
}

// Whoever has the app from Nix sees one installed app: the card says so, the page opens
// on Nix, and its Open and Remove are about the Nix one.
func TestAnAppHeldByNixStaysHeldByNix(t *testing.T) {
	m := ryokuHost(t, model.DistroArch, true)
	item := m.app(t, "ryoku:ryotunes")
	repo, nix := m.at(t, item, model.ProviderPacman), m.at(t, item, model.ProviderNixProfile)
	m.put(m.own, item.Variants[model.DistroArch][nix].ProfileName)
	_, w := m.page(t, "ryoku:ryotunes")
	if got := m.shown(t, item); got != nix {
		t.Errorf("the page opens on variant %d, want the Nix one at %d", got, nix)
	}
	if m.a.service.VariantInstalled(item.ID, repo) {
		t.Error("the check found a repository copy that is not there")
	}
	if !w.live("Remove") || w.live("Install") || !w.live("Open") {
		t.Errorf("the page does not read as one installed app: %s", w.labels())
	}
	a := m.a
	for _, op := range []provider.Operation{provider.Update, provider.Remove} {
		plan, err := a.service.Plan(item, model.DistroArch, m.shown(t, item), op)
		if err != nil {
			t.Fatalf("%v of the Nix app: %v", op, err)
		}
		if plan.Variant.Kind != model.ProviderNixProfile {
			t.Errorf("%v would go to %s, not to Nix", op, plan.Variant.Kind)
		}
	}
	// the Installed page keeps it while it is here, and only through Nix
	if got := m.scan(t); !slices.ContainsFunc(got, func(entry service.Installed) bool {
		return entry.App.ID == item.ID && entry.VariantIndex == nix && m.a.installedSourceEnabled(entry)
	}) {
		t.Errorf("the Installed page left the Nix app out: %+v", got)
	}
	if slices.ContainsFunc(m.a.installed, func(entry service.Installed) bool {
		return entry.App.ID == item.ID && entry.VariantIndex == repo
	}) {
		t.Error("the Installed page found a repository copy that is not there")
	}
	j := m.agree(t, w, "Remove")
	if err := j.err; err != nil {
		t.Fatalf("the removal failed: %v", err)
	}
	if got := m.ran(); !strings.Contains(got, "profile remove ryotunes") {
		t.Errorf("the removal ran:\n%s", got)
	}
	if slices.Contains(m.names(m.own), "ryotunes") {
		t.Error("the profile still lists it after Remove")
	}
}

// Whoever has the app from Ryoku's repository, also when a terminal or the desktop put it
// there, sees one installed app: Open and Remove act on that package.
func TestAnAppFromTheRepositoryStaysInstalled(t *testing.T) {
	kinds := map[model.Distro]model.ProviderKind{
		model.DistroArch: model.ProviderPacman, model.DistroCachyOS: model.ProviderPacman,
		model.DistroFedora: model.ProviderDNF, model.DistroVoid: model.ProviderXBPS,
	}
	drops := map[string]string{
		string(model.DistroArch): "pacman -Rns --noconfirm ryotunes", string(model.DistroCachyOS): "pacman -Rns --noconfirm ryotunes",
		string(model.DistroFedora): "dnf remove -y ryotunes", string(model.DistroVoid): "xbps-remove -Ry ryotunes",
	}
	m := ryokuHost(t, model.DistroArch, false)
	for _, distro := range four {
		t.Run(string(distro), func(t *testing.T) {
			m.on(t, distro)
			m.put(m.holds, "ryotunes")
			item, w, at := m.installedPage(t, "ryoku:ryotunes")
			repo := m.at(t, item, kinds[distro])
			if at != repo {
				t.Errorf("the page opens on variant %d, want the repository at %d", at, repo)
			}
			if item.Variants[distro][at].Channel != "ryoku" {
				t.Errorf("the page opens on %v, not on Ryoku's own package", item.Variants[distro][at])
			}
			// Open asks the desktop's launcher, the same as any native kind
			w.pressLive(t, "Open")
			m.launched(t, w, "ryotunes")
			j := m.agree(t, w, "Remove")
			if err := j.err; err != nil {
				t.Fatalf("the removal failed: %v", err)
			}
			if got := m.ran(); !strings.Contains(got, drops[string(distro)]) {
				t.Errorf("the machine ran:\n%s\nwant %q", got, drops[string(distro)])
			}
			if slices.Contains(m.held(), "ryotunes") {
				t.Error("the package is still on the machine after Remove")
			}
		})
	}
}

// A repository that holds no such package must not offer it, so that no Install can be
// pressed and then fail: ryoni is built for Arch alone, and its Nix way opens no window.
func TestAPackageTheRepositoryLacksIsNotOffered(t *testing.T) {
	for _, want := range []struct {
		distro model.Distro
		kind   model.ProviderKind
		here   bool
	}{
		{model.DistroArch, model.ProviderPacman, true},
		{model.DistroCachyOS, model.ProviderPacman, true},
		{model.DistroFedora, model.ProviderDNF, false},
		{model.DistroVoid, model.ProviderXBPS, false},
	} {
		t.Run(string(want.distro), func(t *testing.T) {
			m := ryokuHost(t, want.distro, true)
			item, w := m.page(t, "ryoku:ryoni")
			at := slices.IndexFunc(item.Variants[want.distro], func(v model.Variant) bool { return v.Channel == "ryoku" })
			if want.here != (at >= 0) {
				t.Fatalf("%s: the store claims a ryoni package %v, the folders hold one: %v", want.distro, at, want.here)
			}
			if !want.here {
				if w.live("Install") {
					t.Errorf("%s: ryoni is offered: %s", want.distro, w.labels())
				}
				return
			}
			// the page opens on the package the folders hold
			holds, kind := at, want.kind
			if got := m.shown(t, item); got != holds {
				t.Errorf("%s: ryoni opens on variant %d, not on %d", want.distro, got, holds)
			}
			if !w.live("Install") {
				t.Errorf("%s: no Install for ryoni: %s", want.distro, w.labels())
			}
			plan, err := m.a.service.Plan(item, want.distro, holds, provider.Install)
			if err != nil {
				t.Fatalf("%s: plan: %v", want.distro, err)
			}
			if plan.Variant.Kind != kind {
				t.Errorf("%s: ryoni would be installed through %s, not %s", want.distro, plan.Variant.Kind, kind)
			}
			step := strings.Join(append([]string{plan.Steps[0].Executable}, plan.Steps[0].Args...), " ")
			if !strings.Contains(step, "ryoni") {
				t.Errorf("%s: the step is %q", want.distro, step)
			}
		})
	}
}

// Both at once: the page keeps one app and says it is here, on the source it was told
// about first, which is the repository.
func TestAnAppHeldBothWaysStaysOneApp(t *testing.T) {
	m := ryokuHost(t, model.DistroArch, true, "ryotunes")
	item := m.app(t, "ryoku:ryotunes")
	repo, nix := m.at(t, item, model.ProviderPacman), m.at(t, item, model.ProviderNixProfile)
	m.put(m.own, item.Variants[model.DistroArch][nix].ProfileName)
	_, w := m.page(t, "ryoku:ryotunes")
	if got := m.shown(t, item); got != repo {
		t.Errorf("both at once opens on variant %d, want the repository at %d", got, repo)
	}
	if !w.live("Remove") || w.live("Install") || !w.live("Open") {
		t.Errorf("both at once does not read as one installed app: %s", w.labels())
	}
	// the Installed page lists what is here, so it carries both rows
	var rows []int
	for _, got := range m.a.service.ScanInstalled(context.Background(), model.DistroArch) {
		if got.App.ID == item.ID && m.a.installedSourceEnabled(got) {
			rows = append(rows, got.VariantIndex)
		}
	}
	if !slices.Contains(rows, repo) || !slices.Contains(rows, nix) {
		t.Errorf("the Installed page shows %v of the two copies", rows)
	}
}

// A page opened before its own check ends follows what the check finds, and does not stay
// on the repository's Install for someone who has the app from Nix.
func TestThePageFollowsTheCheckItStarted(t *testing.T) {
	m := ryokuHost(t, model.DistroArch, true)
	item := m.app(t, "ryoku:ryotunes")
	nix := m.at(t, item, model.ProviderNixProfile)
	m.put(m.own, item.Variants[model.DistroArch][nix].ProfileName)
	m.a.navigate(viewBrowse)
	m.a.openDetail(item) // nothing is known about the machine yet: the check starts now
	w := newStoreWindow(m.a, pageSize)
	m.rest(t, item.ID)
	w.frames()
	if w.live("Install") {
		t.Errorf("after the check the page still offers a second install: %s", w.labels())
	}
	if !w.live("Remove") {
		t.Errorf("after the check the page does not know the app is here: %s", w.labels())
	}
	if got := m.shown(t, item); got != nix {
		t.Errorf("the page sits on variant %d, want the Nix one the check found at %d", got, nix)
	}
}

// RyoManager comes with the desktop, so its own package is there to be seen as installed
// on every distribution whose folders hold it.
func TestRyoManagerComesWithTheDesktop(t *testing.T) {
	kinds := map[model.Distro]model.ProviderKind{
		model.DistroArch: model.ProviderPacman, model.DistroCachyOS: model.ProviderPacman,
		model.DistroFedora: model.ProviderDNF, model.DistroVoid: model.ProviderXBPS,
	}
	m := ryokuHost(t, model.DistroArch, false)
	for _, distro := range four {
		t.Run(string(distro), func(t *testing.T) {
			m.on(t, distro)
			m.put(m.holds, "ryomanager")
			item, _, chosen := m.installedPage(t, "ryoku:ryomanager")
			at := m.at(t, item, kinds[distro])
			if item.Variants[distro][at].Package != "ryomanager" || item.Variants[distro][at].Channel != "ryoku" {
				t.Fatalf("%s: %v is not the desktop's own package", distro, item.Variants[distro][at])
			}
			if chosen != at {
				t.Errorf("%s: the page opens on variant %d, want the repository at %d", distro, chosen, at)
			}
			plan, err := m.a.service.Plan(item, distro, chosen, provider.Remove)
			if err != nil {
				t.Fatalf("%s: plan: %v", distro, err)
			}
			if plan.Variant.Kind != kinds[distro] {
				t.Errorf("%s: Remove would go to %s", distro, plan.Variant.Kind)
			}
		})
	}
}

// A removal that would take the desktop with it is refused, and the refusal is what the
// page shows: dnf weighs it first, pacman and xbps say it as they fail.
func TestARemovalTheDesktopNeedsIsRefused(t *testing.T) {
	for _, want := range []struct {
		distro model.Distro
		step   string
	}{
		{model.DistroFedora, "dnf remove -y ryomanager"},
		{model.DistroArch, "pacman -Rns --noconfirm ryomanager"},
	} {
		t.Run(string(want.distro), func(t *testing.T) {
			m := ryokuHost(t, want.distro, false, "ryomanager")
			m.needs("ryomanager")
			_, w, _ := m.installedPage(t, "ryoku:ryomanager")
			j := m.agree(t, w, "Remove")
			if j.err == nil {
				t.Fatalf("%s: the removal of a package the desktop needs went through", want.distro)
			}
			if !strings.Contains(strings.ToLower(j.err.Error()), "other programs need") &&
				!strings.Contains(m.ran(), want.step) {
				t.Errorf("%s: the refusal is not the store's own words: %v", want.distro, j.err)
			}
			if !slices.Contains(m.held(), "ryomanager") {
				t.Errorf("%s: the package the desktop needs went off the machine", want.distro)
			}
			m.rest(t, "ryoku:ryomanager") // a transaction leaves the store unsure, so it looks again
			w.frames()
			if !w.live("Remove") {
				t.Errorf("%s: the page no longer knows the app is here: %s", want.distro, w.labels())
			}
			said := w.labels()
			if !strings.Contains(said, "Other programs need") {
				t.Errorf("%s: the page does not show the refusal: %s", want.distro, said)
			}
		})
	}
}

// nixHeld is an Arch computer that has Ryotunes from Nix, Ryoku's repository being there
// too, and the store not yet knowing what it holds.
func nixHeld(t *testing.T) (*ryokuMachine, model.Application) {
	t.Helper()
	m := ryokuHost(t, model.DistroArch, true)
	item := m.app(t, "ryoku:ryotunes")
	m.put(m.own, item.Variants[model.DistroArch][m.at(t, item, model.ProviderNixProfile)].ProfileName)
	return m, item
}

// cardOf is the front page searching for the app, so its card is on show.
func cardOf(t *testing.T, m *ryokuMachine) *storeWindow {
	t.Helper()
	m.a.navigate(viewDiscover)
	m.a.query.SetText("ryotunes")
	return newStoreWindow(m.a, image.Pt(1280, 900))
}

// The start-up scan can take 45 s, and a card pressed in that time does not know the app
// is already there: it must send the person to the page, which waits for its own check.
func TestTheCardWaitsWhileTheStoreIsStillLooking(t *testing.T) {
	m, item := nixHeld(t)
	m.a.scanBusy = true // the real store is in this state from its first frame
	w := cardOf(t, m)
	if !w.live("Get") {
		t.Fatalf("the card offers nothing to press: %s", w.labels())
	}
	w.pressLive(t, "Get")
	w.frames()
	if got := m.ran(); got != "" {
		t.Fatalf("a package manager ran before the store had looked: %s", got)
	}
	if m.a.asking.Dialog.Open || len(m.a.jobs) != 0 {
		t.Fatalf("the card asked to install what may be installed: %s", w.labels())
	}
	if m.a.selectedID != item.ID {
		t.Fatalf("Get went nowhere instead of the page: %s", w.labels())
	}
	m.rest(t, item.ID) // the page asked the machine, and its answer came back
	w.frames()
	if w.live("Install") || !w.live("Remove") {
		t.Fatalf("the page it was sent to still wants a second copy: %s", w.labels())
	}
}

// Once the store has looked, the card is itself again: an app that is here reads as here,
// and one that is not is got from Ryoku's repository.
func TestTheCardActsOnceTheStoreHasLooked(t *testing.T) {
	m, item := nixHeld(t)
	nix := item.Variants[model.DistroArch][m.at(t, item, model.ProviderNixProfile)].ProfileName
	m.scan(t)
	w := cardOf(t, m)
	if w.live("Get") {
		t.Fatalf("the card of an app the machine has still asks to get it: %s", w.labels())
	}
	m.take(m.own, nix)
	m.scan(t)
	w.frames()
	if !w.live("Get") {
		t.Fatalf("the card of an app that is not here offers nothing: %s", w.labels())
	}
	w.pressLive(t, "Get")
	w.frames()
	w.pressLive(t, "Install")
	if len(m.a.jobs) == 0 {
		t.Fatalf("the card's Get started nothing: %s", m.ran())
	}
	m.a.settle(t, m.a.jobs[0])
	if got := m.ran(); !strings.Contains(got, "pacman -S --needed --noconfirm ryotunes") {
		t.Fatalf("it did not go to Ryoku's repository: %s", got)
	}
}
