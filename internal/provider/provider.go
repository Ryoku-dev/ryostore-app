package provider

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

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
// one of them. UTF-8 keeps a name with accents whole.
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
	cmd.Env = CommandEnv()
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
