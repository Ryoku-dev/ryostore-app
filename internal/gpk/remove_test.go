package gpk

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The sentences of STO-28, asked for as text because that is what the page shows.
const (
	needsOthers = "Other programs need this one (%s), so it was not removed."
	needsSome   = "Other programs need this one, so it was not removed."
	cannotCheck = "The Store could not check what else this would remove, so nothing was removed. Try again."
)

// dnfMeasured is dnf5's dry answer, measured on Fedora 44 with
// LC_ALL=C.UTF-8: no password, nothing changed, exit 1 with "Operation aborted
// by the user". Only the words under "Removing dependent packages:" matter.
const dnfMeasured = `Package             Arch   Version            Repository                            Size
Removing:
 gnupg2             x86_64 0:2.4.9-5.fc44     4111fdab6da64df386bf1b4cbc945426   6.5 MiB
Removing dependent packages:
 dnf5-plugins       x86_64 0:5.4.1.0-1.fc44   4111fdab6da64df386bf1b4cbc945426   1.6 MiB
Removing unused dependencies:
 file-libs          x86_64 0:5.46-9.fc44      4111fdab6da64df386bf1b4cbc945426  11.9 MiB

Transaction Summary:
 Removing:          19 packages

Operation aborted by the user.
`

// dnfPlan writes that shape for any names, for the counts past three matter too.
func dnfPlan(target string, dependents, unused []string) string {
	row := func(name string) string {
		return fmt.Sprintf(" %-18s x86_64 0:1.0-1.fc44 4111fdab6da64df386bf1b4cbc945426   1.6 MiB", name)
	}
	var b strings.Builder
	b.WriteString("Package             Arch   Version            Repository                            Size\nRemoving:\n" + row(target) + "\n")
	if len(dependents) > 0 {
		b.WriteString("Removing dependent packages:\n")
		for _, n := range dependents {
			b.WriteString(row(n) + "\n")
		}
	}
	if len(unused) > 0 {
		b.WriteString("Removing unused dependencies:\n")
		for _, n := range unused {
			b.WriteString(row(n) + "\n")
		}
	}
	b.WriteString("\nTransaction Summary:\n Removing:          19 packages\n\nOperation aborted by the user.\n")
	return b.String()
}

// dnfAsks stands in for dnf: it writes down how it was called and answers.
func dnfAsks(answer string) string {
	return `printf 'dnf %s\n' "$*" >> "$dir/calls"
printf 'LANG=%s LC_ALL=%s\n' "$LANG" "$LC_ALL" >> "$dir/calls"
cat <<'PLAN'
` + answer + `
PLAN
exit 1`
}

// gpkRemoves stands in for gpk: a remove there would have changed the system.
const gpkRemoves = `printf 'gpk %s\n' "$*" >> "$dir/gpk-calls"
echo '{"event":"done","ok":true,"exit":0,"error":""}'`

func logged(t *testing.T, dir, file string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(raw)
}

// removed asks the Store to remove one package and returns its error and its log.
func removed(t *testing.T, c *Client, name string) (error, []string) {
	t.Helper()
	var logs []string
	err := c.Remove(context.Background(), name, "dnf", func(e Event) {
		if e.Event == "log" {
			logs = append(logs, e.Line)
		}
	})
	return err, logs
}

func TestRemoveRefusedWhileOthersNeedIt(t *testing.T) {
	dir := fakePath(t, map[string]string{"dnf": dnfAsks(dnfMeasured)})
	c := fakeGpk(t, dir, gpkRemoves)
	err, logs := removed(t, c, "gnupg2")
	if err == nil || err.Error() != fmt.Sprintf(needsOthers, "dnf5-plugins") {
		t.Fatalf("the removal must be refused with the name, got %v", err)
	}
	// one name fits in the sentence, so the log stays empty for no reason
	if len(logs) != 0 {
		t.Fatalf("nothing was run, so nothing was logged, got %v", logs)
	}
	if g := logged(t, dir, "gpk-calls"); g != "" {
		t.Fatalf("gpk was asked to remove it:\n%s", g)
	}
}

func TestRemoveRefusedWithThreeNamesJoined(t *testing.T) {
	dir := fakePath(t, map[string]string{"dnf": dnfAsks(dnfPlan("gnupg2", []string{"dnf5-plugins", "dnf5", "koji"}, nil))})
	c := fakeGpk(t, dir, gpkRemoves)
	err, _ := removed(t, c, "gnupg2")
	if err == nil || err.Error() != fmt.Sprintf(needsOthers, "dnf5-plugins, dnf5, koji") {
		t.Fatalf("three names are still shown, got %v", err)
	}
}

func TestRemoveOfFourOthersSaysThemAllInTheLog(t *testing.T) {
	four := []string{"dnf5-plugins", "dnf5", "koji", "python3-gpg"}
	dir := fakePath(t, map[string]string{"dnf": dnfAsks(dnfPlan("gnupg2", four, nil))})
	c := fakeGpk(t, dir, gpkRemoves)
	err, logs := removed(t, c, "gnupg2")
	if err == nil || err.Error() != needsSome {
		t.Fatalf("four names make the sentence short, got %v", err)
	}
	want := "Needed by: " + strings.Join(four, ", ")
	if len(logs) != 1 || logs[0] != want {
		t.Fatalf("the log must carry every name, got %v", logs)
	}
	if g := logged(t, dir, "gpk-calls"); g != "" {
		t.Fatalf("gpk was asked to remove it:\n%s", g)
	}
}

// "Removing unused dependencies" is what this package alone needed. That is fine
// and never a reason to refuse.
func TestRemoveOfOnlyUnusedDependenciesGoesOn(t *testing.T) {
	dir := fakePath(t, map[string]string{"dnf": dnfAsks(dnfPlan("cowsay", nil, []string{"perl", "files"}))})
	c := fakeGpk(t, dir, gpkRemoves)
	err, logs := removed(t, c, "cowsay")
	if err != nil {
		t.Fatalf("unused dependencies are no reason to refuse: %v", err)
	}
	if len(logs) != 0 {
		t.Fatalf("no refusal, so no sentence in the log, got %v", logs)
	}
	if g := logged(t, dir, "gpk-calls"); !strings.Contains(g, "gpk remove cowsay -yes -events -quiet") {
		t.Fatalf("gpk must do the removal, calls:\n%s", g)
	}
}

func TestRemoveAsksDnfInEnglishWithAssumeno(t *testing.T) {
	t.Setenv("LANG", "fr_FR.UTF-8")
	t.Setenv("LC_ALL", "de_DE.UTF-8")
	dir := fakePath(t, map[string]string{"dnf": dnfAsks(dnfPlan("cowsay", nil, []string{"files"}))})
	c := fakeGpk(t, dir, gpkRemoves)
	if err, _ := removed(t, c, "cowsay"); err != nil {
		t.Fatal(err)
	}
	calls := logged(t, dir, "calls")
	if !strings.Contains(calls, "dnf remove --assumeno cowsay\n") {
		t.Fatalf("dnf must be asked with --assumeno and no -y, calls:\n%s", calls)
	}
	if !strings.Contains(calls, "LANG=C.UTF-8 LC_ALL=C.UTF-8\n") {
		t.Fatalf("the answer is read off English words, calls:\n%s", calls)
	}
}

// dnf5 knows no "--", so a name that opens with a dash cannot be fenced off.
func TestRemoveOfANameThatOpensWithADash(t *testing.T) {
	dir := fakePath(t, map[string]string{"dnf": dnfAsks(dnfMeasured)})
	c := fakeGpk(t, dir, gpkRemoves)
	err, _ := removed(t, c, "-helpers")
	if err == nil || err.Error() != cannotCheck {
		t.Fatalf("got %v", err)
	}
	if strings.Contains(logged(t, dir, "calls"), "dnf ") {
		t.Fatalf("dnf was asked at all:\n%s", logged(t, dir, "calls"))
	}
	if g := logged(t, dir, "gpk-calls"); g != "" {
		t.Fatalf("gpk was asked to remove it:\n%s", g)
	}
}

func TestRemoveRefusedWhenDnfCannotAnswer(t *testing.T) {
	dir := fakePath(t, map[string]string{"dnf": dnfAsks("Transaction failed: cannot write to /var/lib/rpm")})
	c := fakeGpk(t, dir, gpkRemoves)
	err, _ := removed(t, c, "gnupg2")
	if err == nil || err.Error() != cannotCheck {
		t.Fatalf("rubbish is no answer, got %v", err)
	}
	if g := logged(t, dir, "gpk-calls"); g != "" {
		t.Fatalf("gpk was asked to remove it:\n%s", g)
	}
}

func TestRemoveRefusedWhenDnfIsMissing(t *testing.T) {
	dir := t.TempDir()
	c := fakeGpk(t, dir, gpkRemoves)
	// PATH holds the gpk stand-in only: no dnf here, and never this machine's
	t.Setenv("PATH", dir)
	err, _ := removed(t, c, "gnupg2")
	if err == nil || err.Error() != cannotCheck {
		t.Fatalf("got %v", err)
	}
	if g := logged(t, dir, "gpk-calls"); g != "" {
		t.Fatalf("gpk was asked to remove it:\n%s", g)
	}
}

// A package that is not there has nothing to weigh; gpk says it is absent.
func TestRemoveOfAnAbsentPackageGoesOn(t *testing.T) {
	dir := fakePath(t, map[string]string{"dnf": dnfAsks("No packages to remove.")})
	c := fakeGpk(t, dir, gpkRemoves)
	if err, _ := removed(t, c, "gnupg2"); err != nil {
		t.Fatalf("got %v", err)
	}
	if g := logged(t, dir, "gpk-calls"); !strings.Contains(g, "remove") {
		t.Fatalf("gpk must do the removal, calls:\n%s", g)
	}
}

func TestRemoveCancelledDuringTheCheck(t *testing.T) {
	dir := fakePath(t, map[string]string{"dnf": "exec sleep 30 >/dev/null 2>&1"})
	c := fakeGpk(t, dir, gpkRemoves)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- c.Remove(ctx, "gnupg2", "dnf", func(e Event) {})
	}()
	time.Sleep(300 * time.Millisecond)
	cancel()
	var err error
	select {
	case err = <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("the cancelled removal never ended")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancel ends as cancelled, got %v", err)
	}
	if g := logged(t, dir, "gpk-calls"); g != "" {
		t.Fatalf("gpk was asked to remove it:\n%s", g)
	}
}

// Only dnf takes other programs along, so only dnf is asked.
func TestPacmanRemoveNeverAsksDnf(t *testing.T) {
	dir := fakePath(t, map[string]string{"dnf": dnfAsks(dnfMeasured), "pacman": "exit 0"})
	c := fakeGpk(t, dir, gpkRemoves)
	if err := c.Remove(context.Background(), "gnupg2", "pacman", nil); err != nil {
		t.Fatal(err)
	}
	if d := logged(t, dir, "calls"); d != "" {
		t.Fatalf("dnf was asked for a pacman package:\n%s", d)
	}
	if g := logged(t, dir, "gpk-calls"); !strings.Contains(g, "remove") {
		t.Fatalf("gpk must do the removal, calls:\n%s", g)
	}
}

// The check passed, gpk removed one package and broke on the next. "Nothing was
// removed" would be a lie here, so gpk's own error is all the page may say.
func TestRemoveThatBrokeHalfwayKeepsItsOwnError(t *testing.T) {
	dir := fakePath(t, map[string]string{"dnf": dnfAsks(dnfPlan("cowsay", nil, []string{"file-libs"}))})
	c := fakeGpk(t, dir, `printf 'gpk %s\n' "$*" >> "$dir/gpk-calls"
echo '{"event":"log","line":"Removing cowsay-3.03-1.noarch"}'
echo '{"event":"done","ok":false,"exit":1,"error":"cannot write rpm database"}'
exit 1`)
	err, logs := removed(t, c, "cowsay")
	if err == nil || err.Error() != "cannot write rpm database" {
		t.Fatalf("gpk's own error must stand, got %v", err)
	}
	if g := logged(t, dir, "gpk-calls"); !strings.Contains(g, "remove") {
		t.Fatalf("the check passed, so gpk must have been asked:\n%s", g)
	}
	for _, claim := range []string{"nothing was removed", "was not removed", "could not check", "Needed by"} {
		if strings.Contains(err.Error()+strings.Join(logs, "\n"), claim) {
			t.Fatalf("the removal claims %q: err=%v logs=%v", claim, err, logs)
		}
	}
}
