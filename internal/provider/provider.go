package provider

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"
	"github.com/Ryoku-dev/ryostore-app/internal/model"
)

type Operation string

const (
	Install Operation = "install"
	Remove  Operation = "remove"
	Update  Operation = "update"
)

type Step struct {
	Title      string
	Executable string
	Args       []string
	Elevated   bool
}

type Plan struct {
	AppID     string
	AppName   string
	Distro    model.Distro
	Variant   model.Variant
	Operation Operation
	Steps     []Step
	Warnings  []string
}

func (p Plan) Summary() string {
	verb := operationLabel(string(p.Operation))
	return fmt.Sprintf("%s %s with %s", verb, p.AppName, p.Variant.Kind.DisplayName())
}

// NotInstalledError is the answer when the package manager reported no trouble
// and the package is still missing. Code asks for this type, never for the
// sentence, which changes with the language.
type NotInstalledError struct{ name string }

func (e NotInstalledError) Error() string {
	return i18n.Tf("%s is not installed. The package manager finished without an error, but the package is not there.", e.name)
}

// NotInstalled makes that error. gpk 0.7 does this on Void, where xbps prints
// "Aborting!" and exits 0 after a question nobody answered.
func NotInstalled(name string) error {
	return NotInstalledError{name}
}

// NeedsOthersError is the answer when a removal would take other programs along.
// The names are shown while there are few; past three the sentence stays short
// and the whole list goes to the job's log.
type NeedsOthersError struct{ names []string }

func (e NeedsOthersError) Error() string {
	if len(e.names) > 3 {
		return i18n.T("Other programs need this one, so it was not removed.")
	}
	return i18n.Tf("Other programs need this one (%s), so it was not removed.", strings.Join(e.names, ", "))
}

// NeedsOthers makes that error for the packages that would go with this one.
func NeedsOthers(names []string) error {
	return NeedsOthersError{names}
}

// UncheckedRemovalError is the answer when the Store could not ask what a removal
// would take along. It is written while nothing has changed yet, so it may promise
// that nothing was removed.
type UncheckedRemovalError struct{}

func (UncheckedRemovalError) Error() string {
	return i18n.T("The Store could not check what else this would remove, so nothing was removed. Try again.")
}

type Backend interface {
	Kind() model.ProviderKind
	Available() bool
	Installed(context.Context, model.Variant) bool
	Plan(model.Application, model.Distro, model.Variant, Operation) (Plan, error)
}

// Querier is a backend that can tell its question apart from its answer: a command that
// fails says "I do not know", which is not the same as "not installed".
type Querier interface {
	Queried(context.Context, model.Variant) (bool, error)
}

type UpdateChecker interface {
	UpdateAvailable(context.Context, model.Variant) bool
}

type VariantAvailability interface {
	AvailableVariant(model.Variant) bool
}

type DistroAvailability interface {
	AvailableFor(model.Distro) bool
}

type Runner interface {
	Run(context.Context, Step) ([]byte, error)
}

type ExecRunner struct{}

// CommandEnv is the environment for a package manager: the person's own, minus the
// variables that choose the manager's language, with English on. The Store reads the
// answer to name a cause (internal/ui/failure.go), so a Spanish system hides every
// one of them. UTF-8 keeps a name with accents whole. Flatpak keeps its own
// language instead, see Run.
//
// The Store's own process is left alone on purpose: its words stay in the person's
// language, so this is never paired with os.Setenv.
func CommandEnv() []string {
	var env []string
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "LC_ALL=") || strings.HasPrefix(entry, "LANGUAGE=") {
			continue
		}
		env = append(env, entry)
	}
	return append(env, "LANG=C.UTF-8", "LC_ALL=C.UTF-8")
}

func (ExecRunner) Run(ctx context.Context, step Step) ([]byte, error) {
	// Flatpak reads these same variables to choose the translations it downloads, so
	// English on took every language for one app: 84 instead of 1, hundreds of MB.
	// Nothing here reads the words of an install or an update answer.
	ownLanguage := filepath.Base(step.Executable) == "flatpak"
	name := step.Executable
	args := append([]string(nil), step.Args...)
	if name == "ryostore-portable" {
		resolved, err := localHelper(name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", step.Title, err)
		}
		name = resolved
	}
	if step.Elevated {
		program := name
		var err error
		if name == "ryostore-nix" {
			program, err = trustedHelper(name)
		} else if !filepath.IsAbs(name) {
			program, err = exec.LookPath(name)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", step.Title, err)
		}
		args = append([]string{program}, args...)
		name = "pkexec"
	}
	cmd := exec.CommandContext(ctx, name, args...)
	if !ownLanguage {
		cmd.Env = CommandEnv()
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("%s: %w", step.Title, err)
	}
	return out, nil
}

func Execute(ctx context.Context, runner Runner, plan Plan) (string, error) {
	var output strings.Builder
	for _, step := range plan.Steps {
		out, err := runner.Run(ctx, step)
		output.Write(out)
		if len(out) > 0 && out[len(out)-1] != '\n' {
			output.WriteByte('\n')
		}
		if err != nil {
			return output.String(), err
		}
	}
	return output.String(), nil
}

// removalCheckLimit is how long the check gets for an answer, a test shortens it.
var removalCheckLimit = 60 * time.Second

// CheckRemoval asks dnf what removing name would take along, before anything can ask
// for a password: dnf5 answers this with no password and changes nothing, and ends 1
// saying "Operation aborted by the user". pacman and xbps refuse such a removal
// themselves, so only dnf is asked. What it says under "Removing dependent packages:"
// is a refusal; "Removing unused dependencies" is this package's own leftovers, which
// is fine. tell gets one line naming every program when there are too many to show.
func CheckRemoval(ctx context.Context, name string, tell func(string)) error {
	if strings.HasPrefix(name, "-") {
		return UncheckedRemovalError{} // dnf5 knows no "--", so it would read the name as an option
	}
	check, cancel := context.WithTimeout(ctx, removalCheckLimit)
	defer cancel()
	// a plan and a failure look the same here: only the answer counts, and it must be
	// in English for the words below to be found
	out, _ := ExecRunner{}.Run(check, Step{Title: "Check removal of " + name, Executable: "dnf", Args: []string{"remove", "--assumeno", name}})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if check.Err() != nil {
		return UncheckedRemovalError{} // the check ran out on its own: what it printed is not an answer
	}
	raw := string(out)
	if strings.Contains(strings.ToLower(raw), "no packages to remove") {
		return nil // the package is not there, so there is nothing to weigh
	}
	names, whole, listed := dnfDependents(raw)
	if !whole || listed && len(names) == 0 {
		return UncheckedRemovalError{}
	}
	if len(names) == 0 {
		return nil
	}
	if len(names) > 3 && tell != nil {
		tell(i18n.Tf("Needed by: %s", strings.Join(names, ", ")))
	}
	return NeedsOthers(names)
}

// dnfDependents reads the names under "Removing dependent packages:" up to the
// next line that does not start with a space. whole says the answer reached its end:
// dnf5 5.4.1 signs a finished one with a summary and the abort under it, so an answer
// that stops at a row is a plan it never finished, and the Store may not guess from it.
// listed says the dependent heading was there, which makes a list with no name read
// under it a broken answer rather than an empty one.
func dnfDependents(raw string) (names []string, whole, listed bool) {
	lines := strings.Split(raw, "\n")
	ends := 0 // 1: "Removing:", 2: its summary, 3: the abort after the summary
	for i, line := range lines {
		head := strings.TrimSpace(line)
		if ends == 0 && head == "Removing:" {
			ends = 1
		} else if ends >= 1 && ends < 3 && strings.HasPrefix(head, "Transaction Summary") {
			ends = 2
		} else if ends == 2 && strings.HasPrefix(head, "Operation aborted") {
			ends = 3
		}
		if head != "Removing dependent packages:" {
			continue
		}
		listed = true
		for _, entry := range lines[i+1:] {
			if !strings.HasPrefix(entry, " ") {
				break
			}
			if fields := strings.Fields(entry); len(fields) > 0 {
				names = append(names, fields[0])
			}
		}
	}
	return names, ends == 3, listed
}

func localHelper(name string) (string, error) {
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	candidate := filepath.Join(filepath.Dir(executable), name)
	info, err := os.Stat(candidate)
	if err != nil {
		return "", err
	}
	if info.IsDir() || info.Mode()&0o111 == 0 {
		return "", fmt.Errorf("%s is not executable", candidate)
	}
	return candidate, nil
}

func trustedHelper(name string) (string, error) {
	candidates := []string{}
	if path, err := exec.LookPath(name); err == nil {
		candidates = append(candidates, path)
	}
	if executable, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(executable), name))
	}
	candidates = append(candidates, filepath.Join("/usr/local/bin", name), filepath.Join("/run/current-system/sw/bin", name))
	seen := map[string]bool{}
	for _, path := range candidates {
		if seen[path] {
			continue
		}
		seen[path] = true
		resolved, err := trustedHelperPath(path)
		if err == nil {
			return resolved, nil
		}
	}
	return "", fmt.Errorf("%s must be installed as a root-owned, non-writable system helper", name)
}

func trustedHelperPath(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if info.IsDir() || info.Mode()&0o111 == 0 {
		return "", fmt.Errorf("%s is not executable", resolved)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != 0 || info.Mode().Perm()&0o022 != 0 {
		return "", fmt.Errorf("%s must be root-owned and non-writable by group or others", resolved)
	}
	return resolved, nil
}
