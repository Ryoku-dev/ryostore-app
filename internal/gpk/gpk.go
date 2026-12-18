// Package gpk drives GlazePKG, the machine's package manager front end, for the
// Store's Tools section: search, install and remove through the real system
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
	"strings"
	"sync"
	"time"
)

// systemManagers are the distro and OS package managers the Tools section
// searches. Language ecosystems (pip, npm, cargo...) and app images belong to
// the Apps section or a terminal, not here.
var systemManagers = map[string]bool{
	"pacman": true, "aur": true, "xbps": true, "apt": true, "dnf": true, "yum": true,
	"apk": true, "portage": true, "guix": true, "pkg": true, "pkgsrc": true, "zypper": true,
	"brew": true, "nix": true, "snap": true, "macports": true,
	"chocolatey": true, "scoop": true, "winget": true,
}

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
	Schema int             `json:"schema"`
	Data   json.RawMessage `json:"data"`
}

type Client struct {
	Bin string // the gpk binary; empty means look it up on PATH

	mu        sync.Mutex
	managers  []Manager
	managersAt time.Time
	searches  map[string]searchCache
}

type searchCache struct {
	results []Result
	at      time.Time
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

func (c *Client) run(ctx context.Context, args ...string) ([]byte, error) {
	bin, err := c.binary()
	if err != nil {
		return nil, errors.New("GlazePKG (gpk) is not installed. Install it to browse tools from your package managers.")
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	var out strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &out
	err = cmd.Run()
	return []byte(out.String()), err
}

func decode[T any](raw []byte) (T, error) {
	var env envelope
	var zero T
	if err := json.Unmarshal(raw, &env); err != nil || env.Schema != 1 {
		return zero, fmt.Errorf("gpk did not answer with a readable list")
	}
	var value T
	if err := json.Unmarshal(env.Data, &value); err != nil {
		return zero, fmt.Errorf("gpk did not answer with a readable list")
	}
	return value, nil
}

// Managers lists the system package managers gpk found on this machine,
// cached for five minutes so opening the page never waits on a scan.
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
	all, err := decode[[]Manager](raw)
	if err != nil {
		return nil, err
	}
	var list []Manager
	for _, m := range all {
		if m.Available && systemManagers[m.Name] {
			list = append(list, m)
		}
	}
	c.mu.Lock()
	c.managers, c.managersAt = list, time.Now()
	c.mu.Unlock()
	return list, nil
}

func (c *Client) managerNames(ctx context.Context) (string, error) {
	list, err := c.Managers(ctx)
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return "", errors.New("No system package manager was found on this computer.")
	}
	names := make([]string, len(list))
	for i, m := range list {
		names[i] = m.Name
	}
	return strings.Join(names, ","), nil
}

// Search asks every system manager at once. Scoped to them, gpk answers from
// its own scan cache in well under a second; results are kept for a minute so
// typing and retyping a query stays instant.
func (c *Client) Search(ctx context.Context, query string, limit int) ([]Result, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	managers, err := c.managerNames(ctx)
	if err != nil {
		return nil, err
	}
	key := managers + "\x00" + query
	c.mu.Lock()
	if hit, ok := c.searches[key]; ok && time.Since(hit.at) < time.Minute {
		c.mu.Unlock()
		return hit.results, nil
	}
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if limit <= 0 {
		limit = 60
	}
	raw, err := c.run(ctx, "search", query, "-json", "-quiet", "-limit", fmt.Sprint(limit), "-manager", managers)
	if err != nil {
		// exit 2 is gpk's "nothing found", not a failure
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 2 {
			return nil, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("the package search failed: %w", err)
	}
	results, err := decode[[]Result](raw)
	if err != nil {
		// an empty search prints a plain sentence instead of the envelope
		if strings.Contains(string(raw), "no packages found") {
			return nil, nil
		}
		return nil, err
	}
	c.mu.Lock()
	if c.searches == nil {
		c.searches = map[string]searchCache{}
	}
	if len(c.searches) > 64 {
		c.searches = map[string]searchCache{}
	}
	c.searches[key] = searchCache{results: results, at: time.Now()}
	c.mu.Unlock()
	return results, nil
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
	args := []string{"info", name, "-json", "-quiet"}
	if source != "" {
		args = append(args, "-manager", source)
	}
	raw, err := c.run(ctx, args...)
	if err != nil {
		return Detail{}, fmt.Errorf("gpk could not read %s: %w", name, err)
	}
	return decode[Detail](raw)
}

// Install runs one install, forwarding gpk's progress events. Privilege goes
// through gpk's own auto choice: sudo in a terminal, pkexec in a desktop session.
func (c *Client) Install(ctx context.Context, name, source string, tell func(Event)) error {
	return c.action(ctx, "install", name, source, tell)
}

func (c *Client) Remove(ctx context.Context, name, source string, tell func(Event)) error {
	return c.action(ctx, "remove", name, source, tell)
}

func (c *Client) action(ctx context.Context, action, name, source string, tell func(Event)) error {
	bin, err := c.binary()
	if err != nil {
		return errors.New("GlazePKG (gpk) is not installed. Install it to manage tools from your package managers.")
	}
	args := []string{action, name, "-yes", "-events", "-quiet"}
	if source != "" {
		args = append(args, "-manager", source)
	}
	cmd := exec.CommandContext(ctx, bin, args...)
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
