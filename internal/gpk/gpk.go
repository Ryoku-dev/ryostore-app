// Package gpk drives GlazePKG, the machine's package manager front end, for the
// Store's tools and packages: search, install and remove through the real system
// package managers (pacman, the AUR, XBPS, apt, dnf and the rest).
package gpk

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
)

type Manager struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
	Count     int    `json:"count"`
}

type Result struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Source      string `json:"source"`
	Description string `json:"description"`
	Installed   bool   `json:"installed"`
	// Homepage is the project's page, its source repository when gpk knows it.
	// gpk 0.7 does not send it.
	Homepage string `json:"homepage"`
}

// Found is the answer to a search. Unreachable are the managers that gave none,
// so a short list is not read as the whole truth. DnfUnread is true when dnf is
// here and answered with no packages at all, which a Fedora system never is: the
// gpk behind it cannot read dnf5, so its silence says nothing about the distro's
// own packages.
type Found struct {
	Results     []Result
	Unreachable []string
	DnfUnread   bool
}

type Detail struct {
	Result
	Size      string   `json:"size"`
	SizeBytes int64    `json:"size_bytes"`
	DependsOn []string `json:"depends_on"`
}

// Event is one NDJSON line of an install or remove run. The stream always ends
// with a done event, also when gpk fails before planning.
type Event struct {
	Event  string `json:"event"`
	Action string `json:"action"`
	Steps  []struct {
		Manager string `json:"manager"`
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"steps"`
	Index int    `json:"index"`
	Phase string `json:"phase"`
	Exit  int    `json:"exit"`
	Line  string `json:"line"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

type envelope struct {
	Schema      int             `json:"schema"`
	Data        json.RawMessage `json:"data"`
	Unreachable []string        `json:"unreachable"`
}

type Client struct {
	Bin string // the gpk binary; empty means look it up on PATH

	mu         sync.Mutex
	managers   []Manager
	managersAt time.Time
	searches   map[string]searchCache
}

type searchCache struct {
	found Found
	at    time.Time
}

func New() *Client { return &Client{searches: map[string]searchCache{}} }

// Present reports whether gpk is installed at all.
func (c *Client) Present() bool {
	bin, err := c.binary()
	if err != nil {
		return false
	}
	_, err = os.Stat(bin)
	return err == nil
}

func (c *Client) binary() (string, error) {
	if c.Bin != "" {
		return c.Bin, nil
	}
	return exec.LookPath("gpk")
}

// run gives gpk's answer, and what it said beside it when it failed.
func (c *Client) run(ctx context.Context, args ...string) ([]byte, error) {
	bin, err := c.binary()
	if err != nil {
		return nil, errors.New(i18n.T("GlazePKG (gpk) is not installed. Install it to browse tools from your package managers."))
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	var out, said strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &said
	err = cmd.Run()
	if line := strings.TrimSpace(said.String()); err != nil && line != "" {
		err = fmt.Errorf("%s: %w", strings.TrimPrefix(line, "error: "), err)
	}
	return []byte(out.String()), err
}

func decode[T any](raw []byte) (value T, unreachable []string, err error) {
	var env envelope
	if json.Unmarshal(raw, &env) != nil || env.Schema != 1 || json.Unmarshal(env.Data, &value) != nil {
		return value, nil, errors.New("gpk did not answer with a readable list")
	}
	return value, env.Unreachable, nil
}

// Managers lists every package manager gpk detected on this machine, cached
// for five minutes so opening the page never waits on a scan. gpk auto-detects
// what is installed; the Store offers all of it, not a chosen subset.
func (c *Client) Managers(ctx context.Context) ([]Manager, error) {
	c.mu.Lock()
	if c.managers != nil && time.Since(c.managersAt) < 5*time.Minute {
		list := c.managers
		c.mu.Unlock()
		return list, nil
	}
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	raw, err := c.run(ctx, "managers", "-json", "-quiet")
	if err != nil {
		return nil, fmt.Errorf("gpk could not list the package managers: %w", err)
	}
	all, _, err := decode[[]Manager](raw)
	if err != nil {
		return nil, err
	}
	var list []Manager
	for _, m := range all {
		if m.Available {
			list = append(list, m)
		}
	}
	c.mu.Lock()
	c.managers, c.managersAt = list, time.Now()
	c.mu.Unlock()
	return list, nil
}

// Registry is true for the managers of programming languages. Theirs are mostly
// parts for programmers, and anyone can publish one.
func Registry(manager string) bool {
	switch manager {
	case "npm", "pnpm", "bun", "pip", "pipx", "uv", "cargo", "go", "maven", "mise", "gem", "composer", "luarocks", "opam":
		return true
	}
	return false
}

// twins take packages from the same registry as another manager. gpk asks only
// that one, so what it finds is theirs to install too.
var twins = map[string][]string{"npm": {"pnpm", "bun"}, "pip": {"pipx", "uv"}}

// Sources are the managers here whose packages can be searched for. The others,
// such as go and maven, have no list to look through.
func (c *Client) Sources(ctx context.Context) ([]string, error) {
	list, err := c.Managers(ctx)
	if err != nil {
		return nil, err
	}
	here := func(name string) bool {
		return slices.ContainsFunc(list, func(m Manager) bool { return m.Name == name })
	}
	var names []string
	for _, m := range list {
		switch m.Name {
		case "flatpak", "nix", "local", "go", "maven", "mise", "pkgsrc", "nuget":
			continue
		case "pnpm", "bun":
			if !here("npm") {
				continue
			}
		case "pipx", "uv":
			if !here("pip") {
				continue
			}
		}
		names = append(names, m.Name)
	}
	return names, nil
}

// withTwins repeats what a registry has for every manager here that takes from it.
func withTwins(results []Result, managers []string) []Result {
	var out []Result
	for _, r := range results {
		out = append(out, r)
		for _, twin := range twins[r.Source] {
			if slices.Contains(managers, twin) {
				same := r
				same.Source, same.Installed = twin, false
				out = append(out, same)
			}
		}
	}
	return out
}

// managerNames are the managers to search: the system's, then the languages'.
// Flatpak and Nix are left out, for the Store has those itself. dnfUnread is
// read off the count alone, never off the distribution or gpk's version.
func (c *Client) managerNames(ctx context.Context) (names [2][]string, dnfUnread bool, err error) {
	list, err := c.Managers(ctx)
	if err != nil {
		return names, false, err
	}
	for _, m := range list {
		dnfUnread = dnfUnread || m.Name == "dnf" && m.Count == 0
		switch {
		case m.Name == "flatpak" || m.Name == "nix":
		case Registry(m.Name):
			names[1] = append(names[1], m.Name)
		default:
			names[0] = append(names[0], m.Name)
		}
	}
	return names, dnfUnread, nil
}

// Search asks every manager at once. The languages are asked apart, for npm
// alone can fill the whole answer. Results are kept for a minute, so typing and
// retyping a query stays instant.
func (c *Client) Search(ctx context.Context, query string, limit int) (Found, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return Found{}, nil
	}
	managers, dnfUnread, err := c.managerNames(ctx)
	if err != nil {
		return Found{}, err
	}
	key := fmt.Sprint(managers, limit, "\x00", query)
	c.mu.Lock()
	if hit, ok := c.searches[key]; ok && time.Since(hit.at) < time.Minute {
		c.mu.Unlock()
		return hit.found, nil
	}
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if limit <= 0 {
		limit = 60
	}
	var parts [2]Found
	var failed [2]error
	var wait sync.WaitGroup
	for i, names := range managers {
		if len(names) > 0 {
			wait.Go(func() { parts[i], failed[i] = c.search(ctx, query, limit, names) })
		}
	}
	wait.Wait()
	if err := errors.Join(failed[:]...); err != nil {
		if len(parts[0].Results) == 0 {
			return Found{}, err
		}
		parts[1].Unreachable = managers[1]
	}
	found := Found{Results: append(parts[0].Results, withTwins(parts[1].Results, managers[1])...), Unreachable: append(parts[0].Unreachable, parts[1].Unreachable...), DnfUnread: dnfUnread}
	c.mu.Lock()
	if c.searches == nil || len(c.searches) > 64 {
		c.searches = map[string]searchCache{}
	}
	c.searches[key] = searchCache{found: found, at: time.Now()}
	c.mu.Unlock()
	return found, nil
}

func (c *Client) search(ctx context.Context, query string, limit int, managers []string) (Found, error) {
	raw, err := c.run(ctx, "search", query, "-json", "-quiet", "-limit", fmt.Sprint(limit), "-manager", strings.Join(managers, ","))
	if err != nil {
		// exit 2 is gpk's "nothing found", not a failure
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 2 {
			return Found{}, nil
		}
		if ctx.Err() != nil {
			return Found{}, ctx.Err()
		}
		// gpk 0.7 calls it a failure when pacman finds nothing
		if strings.HasPrefix(err.Error(), "couldn't reach pacman: exit status 1 ") {
			return Found{}, nil
		}
		return Found{}, fmt.Errorf("the package search failed: %w", err)
	}
	results, unreachable, err := decode[[]Result](raw)
	if err != nil {
		// an empty search prints a plain sentence instead of the envelope
		if strings.Contains(string(raw), "no packages found") {
			return Found{}, nil
		}
		return Found{}, err
	}
	// pacman searches its own files, so "unreachable" is gpk 0.7's word for no match
	asked := func(name string) bool { return slices.Contains(managers, name) }
	return Found{
		Results:     slices.DeleteFunc(results, func(r Result) bool { return !asked(r.Source) }),
		Unreachable: slices.DeleteFunc(unreachable, func(name string) bool { return !asked(name) || name == "pacman" }),
	}, nil
}

// Reset forgets cached searches, so an install or remove is reflected at once.
func (c *Client) Reset() {
	c.mu.Lock()
	c.searches = map[string]searchCache{}
	c.mu.Unlock()
}

// Info reads one package's details from the manager that owns it.
func (c *Client) Info(ctx context.Context, name, source string) (Detail, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	args := []string{"info", name, "-json"} // info knows no -quiet
	if source != "" {
		args = append(args, "-manager", source)
	}
	raw, err := c.run(ctx, args...)
	if err != nil {
		return Detail{}, fmt.Errorf("gpk could not read %s: %w", name, err)
	}
	detail, _, err := decode[Detail](raw)
	return detail, err
}

// Installed lists what every manager has installed, asking the managers and
// renewing gpk's kept scan. Only gpk's own installs keep that scan true, and its
// list names no dependency, so the page reads the managers' own databases
// (Databases) beside it. A fresh scan costs 0.47 s with 684 packages, which is
// why the page shows InstalledKept first.
//
// Apps that came from no manager are left out. The Store did not install them,
// and gpk up to 0.7 removes one along with every app that shares its folder.
func (c *Client) Installed(ctx context.Context) ([]Result, error) {
	return c.listInstalled(ctx, true)
}

// InstalledKept answers from gpk's kept scan at once. It can be wrong, so it is
// only the marks shown before the fresh list lands.
func (c *Client) InstalledKept(ctx context.Context) ([]Result, error) {
	return c.listInstalled(ctx, false)
}

func (c *Client) listInstalled(ctx context.Context, fresh bool) ([]Result, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	args := []string{"list", "-json", "-quiet"}
	if fresh {
		args = append(args, "-no-cache")
	}
	raw, err := c.run(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("gpk could not list what is installed: %w", err)
	}
	list, _, err := decode[[]Result](raw)
	return slices.DeleteFunc(list, func(r Result) bool { return r.Source == local }), err
}

// local is gpk's name for what no package manager installed.
const local = "local"

// Databases reads each manager's own database of installed packages: gpk's list
// names only what was asked for by hand, so a package that came in as a
// dependency is missing there. A source whose command is missing or fails is
// absent from the map; a present empty list means the database is here and holds
// none of that kind.
func (c *Client) Databases(ctx context.Context) map[string][]string {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out := map[string][]string{}
	if native, err := shell(ctx, "pacman", "-Qqn"); err == nil {
		out["pacman"] = packageNames(native)
		if foreign, err := shell(ctx, "pacman", "-Qqm"); err == nil {
			out["aur"] = packageNames(foreign)
		} else if foreign == "" && exits(err, 1) {
			out["aur"] = nil // no foreign packages: pacman ends 1 and prints nothing
		}
	}
	if raw, err := shell(ctx, "rpm", "-qa", "--qf", "%{NAME}\n"); err == nil {
		out["dnf"] = packageNames(raw)
	}
	if raw, err := shell(ctx, "xbps-query", "-l"); err == nil {
		out[xbps] = xbpsNames(raw)
	}
	return out
}

func shell(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var out strings.Builder
	cmd.Stdout = &out
	err := cmd.Run()
	return out.String(), err
}

func exits(err error, code int) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == code
}

func packageNames(raw string) []string {
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		if name := strings.TrimSpace(line); name != "" {
			out = append(out, name)
		}
	}
	return out
}

// xbpsNames keeps only packages installed whole (state ii). Each name is what
// stands before the last dash of the version: the names hold dashes too.
func xbpsNames(raw string) []string {
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "ii" {
			continue
		}
		if at := strings.LastIndex(fields[1], "-"); at >= 0 {
			out = append(out, fields[1][:at])
		}
	}
	return out
}

// Install runs one install, forwarding gpk's progress events. gpk leaves its sudo
// default only when told, and sudo cannot ask without a terminal: each failed try
// is a PAM bad password, three lock the account for ten minutes. action pins
// GPK_PRIVILEGE=pkexec: auto would use sudo again where pkexec is missing.
func (c *Client) Install(ctx context.Context, name, source string, tell func(Event)) error {
	if source == xbps {
		// gpk 0.7 runs "xbps-install -S NAME" with no -y: xbps asks a question, gets
		// no answer, prints "Aborting!" and exits 0, so gpk calls it a success.
		// A name behind "--" can never be read as an option by this root command.
		if err := c.command(ctx, provider.Step{Title: "Install " + name, Executable: "xbps-install", Args: []string{"-Sy", "--", name}, Elevated: true}, tell); err != nil {
			return err
		}
		return c.confirm(ctx, name, source)
	}
	// the AUR asks one last time after the package came in, and a cancel there
	// fails gpk although the install worked, so remember how it was before
	before, couldTell := c.present(ctx, name, source)
	err := c.action(ctx, "install", name, source, tell)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if couldTell && !before {
			if here, _ := c.present(ctx, name, source); here {
				return nil
			}
		}
		return err
	}
	return c.confirm(ctx, name, source)
}

func (c *Client) Remove(ctx context.Context, name, source string, tell func(Event)) error {
	if source == local {
		return errors.New(i18n.T("No package manager installed this, so the Store cannot remove it."))
	}
	if source == xbps {
		return c.command(ctx, provider.Step{Title: "Remove " + name, Executable: "xbps-remove", Args: []string{"-y", "--", name}, Elevated: true}, tell)
	}
	if source == "dnf" {
		if err := c.wouldTakeOthers(ctx, name, tell); err != nil {
			return err
		}
	}
	return c.action(ctx, "remove", name, source, tell)
}

// wouldTakeOthers asks dnf what removing name would take along, before anything
// can ask for a password: dnf5 answers this with no password and changes nothing,
// and ends 1 saying "Operation aborted by the user". pacman and xbps refuse such a
// removal themselves, so only dnf is asked. What it says under "Removing dependent
// packages:" is a refusal; "Removing unused dependencies" is this package's own
// leftovers, which is fine.
func (c *Client) wouldTakeOthers(ctx context.Context, name string, tell func(Event)) error {
	if strings.HasPrefix(name, "-") {
		return provider.UncheckedRemovalError{} // dnf5 knows no "--", so it would read the name as an option
	}
	check, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(check, "dnf", "remove", "--assumeno", name)
	// the words below are read off the answer, so dnf must not speak the session's language
	cmd.Env = append(os.Environ(), "LANG=C.UTF-8", "LC_ALL=C.UTF-8")
	var said strings.Builder
	cmd.Stdout, cmd.Stderr = &said, &said
	_ = cmd.Run() // a plan and a failure look the same here: only the answer counts
	if ctx.Err() != nil {
		return ctx.Err()
	}
	raw := said.String()
	if strings.Contains(strings.ToLower(raw), "no packages to remove") {
		return nil // the package is not there, so there is nothing to weigh
	}
	names, planned := dnfDependents(raw)
	if !planned {
		return provider.UncheckedRemovalError{}
	}
	if len(names) == 0 {
		return nil
	}
	if len(names) > 3 && tell != nil {
		tell(Event{Event: "log", Line: i18n.Tf("Needed by: %s", strings.Join(names, ", "))})
	}
	return provider.NeedsOthers(names)
}

// dnfDependents reads the names under "Removing dependent packages:" up to the
// next line that does not start with a space. planned says the answer held a
// transaction at all: without one the Store may not guess.
func dnfDependents(raw string) (names []string, planned bool) {
	lines := strings.Split(raw, "\n")
	for i, line := range lines {
		head := strings.TrimSpace(line)
		if !planned {
			planned = head == "Removing:"
			continue
		}
		if head != "Removing dependent packages:" {
			continue
		}
		for _, entry := range lines[i+1:] {
			if !strings.HasPrefix(entry, " ") {
				break
			}
			if fields := strings.Fields(entry); len(fields) > 0 {
				names = append(names, fields[0])
			}
		}
		return names, true
	}
	return nil, planned
}

// xbps is the one manager gpk cannot be trusted with, for it never answers the
// prompt and still reports ok.
const xbps = "xbps"

// command runs one provider step elevated, and keeps the job's log by forwarding
// every line of what it printed.
func (c *Client) command(ctx context.Context, step provider.Step, tell func(Event)) error {
	out, err := provider.ExecRunner{}.Run(ctx, step)
	if tell != nil {
		for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
			if line != "" {
				tell(Event{Event: "log", Line: line})
			}
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// confirm refuses to call an install a success while the package is not there.
func (c *Client) confirm(ctx context.Context, name, source string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	here, couldTell := c.present(ctx, name, source)
	if here || !couldTell {
		return nil
	}
	return provider.NotInstalled(name)
}

// present asks whether the package is installed, and says whether that could be
// told at all: with nothing to go by the caller keeps the manager's own answer.
func (c *Client) present(ctx context.Context, name, source string) (here bool, couldTell bool) {
	v := model.Variant{Package: name}
	switch source {
	case "pacman", "aur":
		return provider.Pacman().Installed(ctx, v), true
	case "dnf":
		return provider.DNF().Installed(ctx, v), true
	case xbps:
		return provider.XBPS().Installed(ctx, v), true
	}
	args := []string{"list", "-json", "-quiet", "-no-cache"}
	if source != "" {
		args = append(args, "-manager", source)
	}
	raw, err := c.run(ctx, args...)
	if err != nil {
		return false, false
	}
	list, _, err := decode[[]Result](raw)
	if err != nil || len(list) == 0 {
		return false, false
	}
	want := packageName(name)
	for _, r := range list {
		if packageName(r.Name) == want {
			return true, true
		}
	}
	return false, true
}

// packageName makes two spellings of one package comparable: managers differ in
// case and in whether they write a separator as -, _ or .
func packageName(name string) string {
	return strings.NewReplacer("_", "-", ".", "-").Replace(strings.ToLower(name))
}

func (c *Client) action(ctx context.Context, action, name, source string, tell func(Event)) error {
	bin, err := c.binary()
	if err != nil {
		return errors.New(i18n.T("GlazePKG (gpk) is not installed. Install it to manage tools from your package managers."))
	}
	args := []string{action, name, "-yes", "-events", "-quiet"}
	if source != "" {
		args = append(args, "-manager", source)
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	// last one wins, so this beats a GPK_PRIVILEGE the person has set
	cmd.Env = append(os.Environ(), "GPK_PRIVILEGE=pkexec")
	// the manager's own confirmation reads gpk's stdin; -events cannot ask on the stream
	cmd.Stdin = strings.NewReader("y\ny\ny\n")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	var last Event
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		var event Event
		if json.Unmarshal(scanner.Bytes(), &event) != nil {
			continue
		}
		last = event
		if tell != nil {
			tell(event)
		}
	}
	runErr := cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if last.Event == "done" {
		if !last.OK {
			message := last.Error
			if message == "" {
				message = stderr.String()
			}
			return errors.New(strings.TrimSpace(message))
		}
		return nil
	}
	if runErr != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = runErr.Error()
		}
		return errors.New(message)
	}
	return errors.New("gpk ended without a result")
}
