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
