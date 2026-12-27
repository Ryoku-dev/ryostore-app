package gpk

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fake writes a gpk stand-in that answers from canned envelopes, and records
// the arguments it was called with.
func fake(t *testing.T, body string) *Client {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "gpk")
	script := "#!/bin/sh\ndir=$(dirname \"$0\")\nprintf '%s\\n' \"$@\" >> " + filepath.Join(dir, "calls") + "\n" + body
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Client{Bin: bin, searches: map[string]searchCache{}}
}

const managersJSON = `{"gpk_version":"v0.7.0","schema":1,"data":[
 {"name":"pacman","available":true,"count":260},
 {"name":"aur","available":true,"count":45},
 {"name":"pip","available":true,"count":69},
 {"name":"xbps","available":false,"count":0},
 {"name":"flatpak","available":true,"count":3}]}`

func TestManagersKeepsEveryAvailableManager(t *testing.T) {
	c := fake(t, `if [ "$1" = managers ]; then echo '`+managersJSON+`'; exit 0; fi; exit 1`)
	list, err := c.Managers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// gpk auto-detects what is installed; every available manager is offered,
	// language ecosystems included, and an unavailable one is left out
	if len(list) != 4 {
		t.Fatalf("want every available manager (pacman, aur, pip, flatpak), got %+v", list)
	}
	for _, name := range []string{"pacman", "aur", "pip", "flatpak"} {
		found := false
		for _, m := range list {
			if m.Name == name {
				found = true
			}
			if m.Name == "xbps" {
				t.Fatal("an unavailable manager must not be offered")
			}
		}
		if !found {
			t.Fatalf("missing available manager %s", name)
		}
	}
	// the second call is served from cache, without running gpk again
	if _, err := c.Managers(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestSearchParsesResultsAndCaches(t *testing.T) {
	c := fake(t, `if [ "$1" = managers ]; then echo '`+managersJSON+`'; exit 0; fi
if [ "$1" = search ]; then
  echo '{"gpk_version":"v0.7.0","schema":1,"data":[{"name":"ripgrep","version":"16.0.0-1","source":"pacman","description":"fast grep","installed":true}]}'
  exit 0
fi
exit 1`)
	found, err := c.Search(context.Background(), "ripgrep", 10)
	if err != nil {
		t.Fatal(err)
	}
	results := found.Results
	if len(results) != 1 || results[0].Name != "ripgrep" || !results[0].Installed || results[0].Source != "pacman" {
		t.Fatalf("unexpected results: %+v", results)
	}
	if _, err := c.Search(context.Background(), "ripgrep", 10); err != nil {
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(filepath.Join(filepath.Dir(c.Bin), "calls"))
	// npm and pip are asked apart, and the Store has Flatpak itself
	if got := string(calls); !strings.Contains(got, "\npacman,aur\n") || !strings.Contains(got, "\npip\n") || strings.Contains(got, "flatpak") {
		t.Fatalf("search must ask the system and the languages apart, calls:\n%s", got)
	}
}

func TestSearchEmptyIsNotAnError(t *testing.T) {
	c := fake(t, `if [ "$1" = managers ]; then echo '`+managersJSON+`'; exit 0; fi
echo 'no packages found for "nothing"'; exit 2`)
	found, err := c.Search(context.Background(), "nothing", 10)
	if err != nil || found.Results != nil {
		t.Fatalf("empty search should be calm, got %+v, %v", found, err)
	}
}

func TestInstallStreamsEventsAndReportsFailure(t *testing.T) {
	// the Store asks the package manager afterwards, so the stand-in has to answer
	fakePath(t, map[string]string{"pacman": `exit 0`})
	c := fake(t, `if [ "$1" = install ]; then
  cat > "$dir/stdin"
  echo '{"event":"plan","action":"install","steps":[{"manager":"pacman","name":"hello","version":"2.12-1"}]}'
  echo '{"event":"log","index":0,"line":"installing hello"}'
  echo '{"event":"done","ok":true,"exit":0,"error":""}'
  exit 0
fi
exit 1`)
	var events []Event
	if err := c.Install(context.Background(), "hello", "pacman", func(e Event) { events = append(events, e) }); err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[0].Event != "plan" || !events[2].OK {
		t.Fatalf("unexpected events: %+v", events)
	}
	stdin, _ := os.ReadFile(filepath.Join(filepath.Dir(c.Bin), "stdin"))
	if !strings.Contains(string(stdin), "y") {
		t.Fatal("the manager's confirmation must be answered on stdin")
	}

	bad := fake(t, `echo '{"event":"done","ok":false,"exit":1,"error":"Free usage limit reached."}'; exit 1`)
	err := bad.Install(context.Background(), "hello", "aur", nil)
	if err == nil || err.Error() != "Free usage limit reached." {
		t.Fatalf("the done event's error must surface, got %v", err)
	}
}

// gpk 0.7 defaults to sudo, which cannot ask without a terminal and is counted by
// PAM as a bad password. A GPK_PRIVILEGE the person set must not bring it back.
func TestInstallAndRemoveRunPkexecNotSudo(t *testing.T) {
	t.Setenv("GPK_PRIVILEGE", "sudo")
	dir := t.TempDir()
	called := filepath.Join(dir, "called")
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	// stand-ins that note the call, so neither the real sudo nor pkexec runs
	for _, name := range []string{"pkexec", "sudo"} {
		script := "#!/bin/sh\nprintf '%s\\n' " + name + " >> '" + called + "'\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// the Store asks pacman afterwards whether the package came in; that answer is
	// not a privilege call and must not be recorded
	if err := os.WriteFile(filepath.Join(bin, "pacman"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	c := fake(t, `if [ "$GPK_PRIVILEGE" = pkexec ]; then pkexec "$2"; else sudo "$2"; fi
echo '{"event":"done","ok":true,"exit":0,"error":""}'`)
	if err := c.Install(context.Background(), "hello", "pacman", nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Remove(context.Background(), "hello", "pacman", nil); err != nil {
		t.Fatal(err)
	}
	ran, err := os.ReadFile(called)
	if err != nil {
		t.Fatalf("no privilege helper was started: %v", err)
	}
	if got := strings.Fields(string(ran)); len(got) != 2 || got[0] != "pkexec" || got[1] != "pkexec" {
		t.Fatalf("install and remove must run pkexec and never sudo, got %v", got)
	}
}

func TestRemoveUsesTheOwningManager(t *testing.T) {
	c := fake(t, `if [ "$1" = remove ]; then
  echo '{"event":"done","ok":true,"exit":0,"error":""}'
  exit 0
fi
exit 1`)
	if err := c.Remove(context.Background(), "hello", "pacman", nil); err != nil {
		t.Fatal(err)
	}
	calls, _ := os.ReadFile(filepath.Join(filepath.Dir(c.Bin), "calls"))
	if !strings.Contains(string(calls), "-manager") || !strings.Contains(string(calls), "pacman") {
		t.Fatalf("remove must name the manager, calls:\n%s", calls)
	}
}

// Removing Zen from ~/.local/opt/zen with gpk 0.7 deletes all of ~/.local/opt.
func TestAnAppFromNoManagerIsNotTheStoresToRemove(t *testing.T) {
	c := fake(t, `echo '{"schema":1,"data":[{"name":"Zen Browser","source":"local"},{"name":"bat","source":"pacman"}]}'`)
	list, err := c.Installed(context.Background())
	if err != nil || len(list) != 1 || list[0].Name != "bat" {
		t.Fatalf("installed = %+v, %v", list, err)
	}
	if err := c.Remove(context.Background(), "Zen Browser", "local", nil); err == nil {
		t.Fatal("removed an app no manager installed")
	}
	if calls, _ := os.ReadFile(filepath.Join(filepath.Dir(c.Bin), "calls")); strings.Contains(string(calls), "remove") {
		t.Fatalf("gpk was asked to remove it:\n%s", calls)
	}
}

func TestSearchKeepsTheManagersThatGaveNoAnswer(t *testing.T) {
	c := fake(t, `if [ "$1" = managers ]; then echo '`+managersJSON+`'; exit 0; fi
echo 'a warning' >&2
echo '{"schema":1,"data":[{"name":"bat","source":"pacman","homepage":"https://github.com/sharkdp/bat"}],"unreachable":["aur"]}'`)
	found, err := c.Search(context.Background(), "bat", 10)
	if err != nil {
		t.Fatalf("what gpk says beside its answer must not spoil it: %v", err)
	}
	if len(found.Unreachable) != 1 || found.Unreachable[0] != "aur" || found.Results[0].Homepage != "https://github.com/sharkdp/bat" {
		t.Fatalf("found = %+v", found)
	}
}

func TestInfoAsksOnlyWhatGpkKnows(t *testing.T) {
	c := fake(t, `case "$*" in *-quiet*) echo 'flag provided but not defined: -quiet' >&2; exit 1;; esac
echo '{"schema":1,"data":{"name":"bat","source":"pacman","size":"5 MiB","depends_on":["oniguruma"]}}'`)
	d, err := c.Info(context.Background(), "bat", "pacman")
	if err != nil || d.Size != "5 MiB" || len(d.DependsOn) != 1 {
		t.Fatalf("info = %+v, %v", d, err)
	}
}

// gpk 0.7 says it cannot reach pacman when pacman finds nothing.
func TestPacmanFindingNothingIsNoFailure(t *testing.T) {
	c := fake(t, `if [ "$1" = managers ]; then echo '`+managersJSON+`'; exit 0; fi
case "$2" in
frefox) echo "error: couldn't reach pacman: exit status 1 (check your connection)" >&2; exit 1 ;;
offline) echo "error: couldn't reach aur: timeout (check your connection)" >&2; exit 1 ;;
esac
echo '{"schema":1,"data":[{"name":"half","source":"aur"}],"unreachable":["pacman"]}'`)
	if found, err := c.Search(context.Background(), "frefox", 10); err != nil || len(found.Results) != 0 {
		t.Errorf("nothing found: %+v, %v", found, err)
	}
	if found, err := c.Search(context.Background(), "half", 10); err != nil || len(found.Results) != 1 || len(found.Unreachable) != 0 {
		t.Errorf("only the AUR has it: %+v, %v", found, err)
	}
	if _, err := c.Search(context.Background(), "offline", 10); err == nil {
		t.Error("the AUR did not answer, and nobody says so")
	}
}

// PyPI is one place for pip, pipx and uv, and npm's for pnpm and bun. gpk only
// searches it for the first of them.
func TestManagersOfOneRegistryShareWhatItHas(t *testing.T) {
	c := fake(t, `if [ "$1" = managers ]; then echo '{"schema":1,"data":[
{"name":"pacman","available":true},{"name":"pip","available":true},{"name":"uv","available":true},{"name":"pipx","available":false},
{"name":"bun","available":true},{"name":"cargo","available":true},{"name":"go","available":true},{"name":"local","available":true},{"name":"flatpak","available":true}]}'; exit 0; fi
case "$*" in *pacman*) echo '{"schema":1,"data":[]}'; exit 0;; esac
echo '{"schema":1,"data":[{"name":"ruff","source":"pip","installed":true},{"name":"ruff","source":"cargo"}]}'`)
	sources, err := c.Sources(context.Background())
	if got := strings.Join(sources, " "); err != nil || got != "pacman pip uv cargo" {
		t.Fatalf("sources = %q, %v", got, err)
	}
	found, err := c.Search(context.Background(), "ruff", 10)
	var got []string
	for _, r := range found.Results {
		got = append(got, r.Source)
		if r.Source == "uv" && r.Installed {
			t.Error("pip has it, not uv")
		}
	}
	if strings.Join(got, " ") != "pip uv cargo" || err != nil {
		t.Fatalf("results from %v, %v", got, err)
	}
}

// fakePath puts stand-ins first on PATH, so no real pkexec, sudo or package
// manager is ever started, and returns the folder they live in.
func fakePath(t *testing.T, scripts map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range scripts {
		script := "#!/bin/sh\ndir=$(dirname \"$0\")\n" + body + "\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

// fakeGpk is fake with its stand-in written into dir, so the scripts there can
// share one marker file.
func fakeGpk(t *testing.T, dir, body string) *Client {
	t.Helper()
	bin := filepath.Join(dir, "gpk")
	script := "#!/bin/sh\ndir=$(dirname \"$0\")\n" + body + "\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Client{Bin: bin, searches: map[string]searchCache{}}
}

const notThere = "hello is not installed. The package manager finished without an error, but the package is not there."

// gpk 0.7 asks xbps-install without -y, so xbps prints "Aborting!" and exits 0.
func TestXBPSInstallAnswersThePrompt(t *testing.T) {
	dir := fakePath(t, map[string]string{
		"pkexec": `exec "$@"`,
		"xbps-install": `printf 'xbps-install %s\n' "$*" >> "$dir/calls"
yes=0
for a in "$@"; do case "$a" in -[A-Za-z]*) case "$a" in *y*) yes=1 ;; esac ;; esac; done
[ "$yes" = 1 ] || { echo "Do you want to continue? [Y/n]"; echo Aborting!; exit 0; }
echo "xbps-install: installing hello"
touch "$dir/there"`,
		"xbps-remove": `printf 'xbps-remove %s\n' "$*" >> "$dir/calls"`,
		"xbps-query":  `[ -e "$(dirname "$0")/there" ]`,
	})
	// gpk is never started for xbps, so a gpk that would fail proves it stayed out
	c := fake(t, `printf 'gpk %s\n' "$*" > "$dir/gpk-ran"; exit 1`)
	var logs []string
	err := c.Install(context.Background(), "hello", "xbps", func(e Event) {
		if e.Event == "log" {
			logs = append(logs, e.Line)
		}
	})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
	if got := string(calls); !strings.Contains(got, "-Sy -- hello\n") {
		t.Fatalf("xbps-install must be run with -Sy and the name behind --, calls:\n%s", got)
	}
	if len(logs) != 1 || !strings.Contains(logs[0], "installing hello") {
		t.Fatalf("the job keeps its log, got %v", logs)
	}
	if _, err := os.Stat(filepath.Join(dir, "gpk-ran")); err == nil {
		t.Fatal("gpk was started for xbps")
	}
	if err := c.Remove(context.Background(), "hello", "xbps", nil); err != nil {
		t.Fatalf("remove: %v", err)
	}
	calls, _ = os.ReadFile(filepath.Join(dir, "calls"))
	if got := string(calls); !strings.Contains(got, "xbps-remove -y -- hello\n") || strings.Contains(got, "-R") {
		t.Fatalf("xbps-remove must run with -y, no -R and the name behind --, calls:\n%s", got)
	}
}

// The old gpk behaviour, measured three times on a clean Void: Aborting, exit 0.
func TestXBPSAbortIsNotASuccess(t *testing.T) {
	dir := fakePath(t, map[string]string{
		"pkexec":       `exec "$@"`,
		"xbps-install": `echo Aborting!; exit 0`,
		"xbps-query":   `exit 1`,
	})
	c := New()
	c.Bin = filepath.Join(dir, "no-gpk")
	err := c.Install(context.Background(), "hello", "xbps", nil)
	if err == nil || err.Error() != notThere {
		t.Fatalf("got %v", err)
	}
}

// gpk says ok for a pacman package while the package manager itself says no.
func TestInstallIsNotBelievedWhenThePackageIsAbsent(t *testing.T) {
	fakePath(t, map[string]string{"pacman": `exit 1`})
	c := fake(t, `echo '{"event":"done","ok":true,"exit":0,"error":""}'`)
	err := c.Install(context.Background(), "hello", "pacman", nil)
	if err == nil || err.Error() != notThere {
		t.Fatalf("got %v", err)
	}
	fakePath(t, map[string]string{"pacman": `exit 0`})
	if err := c.Install(context.Background(), "hello", "pacman", nil); err != nil {
		t.Fatalf("the package is there: %v", err)
	}
}

// Managers without a command to ask are read from gpk's own list.
func TestInstallChecksTheListOfAnotherManager(t *testing.T) {
	done := `echo '{"event":"done","ok":true,"exit":0,"error":""}'`
	c := fake(t, `case "$1" in
install) `+done+`;;
list) echo '{"schema":1,"data":[{"name":"other","source":"pip"}]}';;
esac`)
	if err := c.Install(context.Background(), "my-pkg", "pip", nil); err == nil || err.Error() != "my-pkg is not installed. The package manager finished without an error, but the package is not there." {
		t.Fatalf("the list has no such package, got %v", err)
	}

	unreadable := fake(t, `case "$1" in
install) `+done+`;;
list) echo 'gpk could not read the list' >&2; exit 1;;
esac`)
	if err := unreadable.Install(context.Background(), "my-pkg", "pip", nil); err != nil {
		t.Fatalf("with nothing to go by keep gpk's answer: %v", err)
	}

	empty := fake(t, `case "$1" in
install) `+done+`;;
list) echo '{"schema":1,"data":[]}';;
esac`)
	if err := empty.Install(context.Background(), "my-pkg", "pip", nil); err != nil {
		t.Fatalf("an empty list says nothing, keep gpk's answer: %v", err)
	}

	spelling := fake(t, `case "$1" in
install) `+done+`;;
list) echo '{"schema":1,"data":[{"name":"My_Pkg","source":"pip"}]}';;
esac`)
	if err := spelling.Install(context.Background(), "my-pkg", "pip", nil); err != nil {
		t.Fatalf("My_Pkg is my-pkg: %v", err)
	}
}

// The last password window of an AUR install only marks the package: cancelling
// it fails gpk although the package came in.
func TestInstallThatFailedButCameInIsASuccess(t *testing.T) {
	dir := fakePath(t, map[string]string{"pacman": `[ -e "$(dirname "$0")/there" ]`})
	c := fakeGpk(t, dir, `case "$1" in install) touch "$dir/there";; esac
echo '{"event":"done","ok":false,"exit":127,"error":"pkexec was cancelled"}'
exit 1`)
	if err := c.Install(context.Background(), "hello", "aur", nil); err != nil {
		t.Fatalf("the package is in now, so the cancel is not a failure: %v", err)
	}

	// it was in before the run too, so there is nothing to rescue and gpk stands
	two := fakePath(t, map[string]string{"pacman": `[ -e "$(dirname "$0")/there" ]`})
	os.WriteFile(filepath.Join(two, "there"), nil, 0o644)
	bad := fakeGpk(t, two, `echo '{"event":"done","ok":false,"exit":1,"error":"the AUR broke"}'
exit 1`)
	if err := bad.Install(context.Background(), "hello", "aur", nil); err == nil || err.Error() != "the AUR broke" {
		t.Fatalf("gpk's error must stand, got %v", err)
	}
}
