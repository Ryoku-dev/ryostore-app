package provider

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// dnfHead is what dnf5 prints above the rows of a dry removal plan, dnfEnds is how
// it signs a finished one. An answer without the ends never got to its end, so it
// says nothing about what the removal would take along.
const (
	dnfHead = "Package             Arch   Version            Repository                            Size\n" +
		"Removing:\n gnupg2             x86_64 0:2.4.9-5.fc44   4111fdab6da64df386bf1b4cbc945426   6.5 MiB\n"
	dnfEnds    = "\nTransaction Summary:\n Removing:          19 packages\n\nOperation aborted by the user.\n"
	dnfDepHead = "Removing dependent packages:\n"
	dnfDepRow  = " dnf5-plugins       x86_64 0:5.4.1.0-1.fc44   4111fdab6da64df386bf1b4cbc945426   1.6 MiB\n"
	dnfDeps    = dnfDepHead + dnfDepRow
)

// dnfSays stands in for dnf: it answers, then does what dnf really does with it.
// The fixtures hold no quote or dollar, which is what the single quotes trip on.
func dnfSays(t *testing.T, answer, end string) string {
	t.Helper()
	if strings.ContainsAny(answer, "'`$\\") {
		t.Fatalf("the stand-in cannot answer with %q", answer)
	}
	return "printf '%s' '" + answer + "'\n" + end
}

func TestCheckRemovalBelievesOnlyAWholeAnswer(t *testing.T) {
	for _, c := range []struct {
		what, answer, end, want string
		names                   []string
	}{
		{what: "killed after the first row", answer: dnfHead, end: "kill -9 $$", want: "unchecked"},
		{what: "killed right after the heading", answer: dnfHead + dnfDepHead, end: "kill -9 $$", want: "unchecked"},
		{what: "a warning line directly under the heading", answer: dnfHead + dnfDepHead + "warning: something\n" + dnfDepRow + dnfEnds, end: "exit 1", want: "unchecked"},
		{what: "both ends missing", answer: dnfHead + dnfDeps, end: "exit 1", want: "unchecked"},
		{what: "whole, own leftovers only", answer: dnfHead + dnfEnds, end: "exit 1", want: "goes on"},
		{what: "whole, dependents named", answer: dnfHead + dnfDeps + dnfEnds, end: "exit 1", want: "needs others", names: []string{"dnf5-plugins"}},
		{what: "the package is not there", answer: "No packages to remove for argument: nosuchthing\n\nNothing to do.\n", end: "exit 0", want: "goes on"},
	} {
		t.Run(c.what, func(t *testing.T) {
			fakeBin(t, map[string]string{"dnf": dnfSays(t, c.answer, c.end)})
			err := CheckRemoval(context.Background(), "gnupg2", nil)
			kind, names := removalKind(err)
			if kind != c.want || strings.Join(names, ",") != strings.Join(c.names, ",") {
				t.Fatalf("got %s %v, want %s %v (%v)", kind, names, c.want, c.names, err)
			}
		})
	}
}

// removalKind says what the Store would do with this answer, and names what it
// found in charge of the package.
func removalKind(err error) (string, []string) {
	switch e := err.(type) {
	case nil:
		return "goes on", nil
	case UncheckedRemovalError:
		return "unchecked", nil
	case NeedsOthersError:
		return "needs others", e.names
	}
	return "other", nil
}

// A dnf that stopped answering must not be read as an answer.
func TestCheckRemovalRefusesAStalledAnswer(t *testing.T) {
	keep := removalCheckLimit
	removalCheckLimit = 100 * time.Millisecond
	t.Cleanup(func() { removalCheckLimit = keep })
	// the redirect closes the answer while the stand-in hangs, so the check is cut
	// off by its own limit instead of by the output pipe
	fakeBin(t, map[string]string{"dnf": "printf 'Removing:\\n'\nprintf ' gnupg2 x86_64 0:2.4.9-5.fc44 fedora 6.5 MiB\\n'\nsleep 5 >/dev/null 2>&1"})
	began := time.Now()
	err := CheckRemoval(context.Background(), "gnupg2", nil)
	if elapsed := time.Since(began); elapsed > 2*time.Second {
		t.Fatalf("the check waited %s for an answer that never came", elapsed)
	}
	if kind, _ := removalKind(err); kind != "unchecked" {
		t.Fatalf("want unchecked, got %s (%v)", kind, err)
	}
}

// A cancel from the page is not the Store's own doubt, and it stays one.
func TestCheckRemovalKeepsTheCallersCancel(t *testing.T) {
	fakeBin(t, map[string]string{"dnf": dnfSays(t, dnfHead+dnfDeps+dnfEnds, "exit 1")})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := CheckRemoval(ctx, "gnupg2", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("want the caller's cancel, got %v", err)
	}
}
