package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ryoku-dev/ryostore-app/internal/model"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
)

// recorder is a runner that writes down every step it was handed, so a test can
// prove nothing ran.
type recorder struct{ steps []provider.Step }

func (r *recorder) Run(_ context.Context, step provider.Step) ([]byte, error) {
	r.steps = append(r.steps, step)
	return []byte("step ran\n"), nil
}

// fakeDNF puts a stand-in dnf first on a PATH of its own. It writes down each call,
// so the machine's dnf is never touched and never needed.
func fakeDNF(t *testing.T, answer string) string {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\nprintf 'dnf %s\\n' \"$*\" >> '" + filepath.Join(dir, "calls") + "'\ncat <<'ANSWER'\n" + answer + "\nANSWER\nexit 1\n"
	if err := os.WriteFile(filepath.Join(dir, "dnf"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

func dnfCalls(t *testing.T, dir string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "calls"))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// removalPlan is dnf5's answer to "dnf remove --assumeno", measured on Fedora 44:
// the programs that go along sit under "Removing dependent packages:", and dnf ends
// with a failure whatever it listed.
func removalPlan(dependents, unused []string) string {
	row := func(name string) string {
		return fmt.Sprintf(" %-16s x86_64 0:1.0-1.fc44 fedora  1.6 MiB", name)
	}
	var b strings.Builder
	b.WriteString("Removing:\n")
	b.WriteString(row("gnupg2") + "\n")
	if len(dependents) > 0 {
		b.WriteString("Removing dependent packages:\n")
		for _, name := range dependents {
			b.WriteString(row(name) + "\n")
		}
	}
	if len(unused) > 0 {
		b.WriteString("Removing unused dependencies:\n")
		for _, name := range unused {
			b.WriteString(row(name) + "\n")
		}
	}
	b.WriteString("\nTransaction Summary:\n Removing:          19 packages\n\nOperation aborted by the user.\n")
	return b.String()
}

func pagePlan(kind model.ProviderKind, op provider.Operation) provider.Plan {
	return provider.Plan{
		AppID:     "store:gnupg2",
		AppName:   "GnuPG",
		Variant:   model.Variant{Kind: kind, Package: "gnupg2"},
		Operation: op,
		Steps:     []provider.Step{{Title: strings.ToUpper(string(op[:1])) + string(op[1:]) + " gnupg2"}},
	}
}

func pageService(t *testing.T) (*Service, *recorder) {
	t.Helper()
	s := New(nil)
	got := map[string]bool{"gnupg2": true}
	for _, kind := range []model.ProviderKind{model.ProviderDNF, model.ProviderPacman, model.ProviderXBPS, model.ProviderFlatpak} {
		s.Backends[kind] = fakeBackend{kind: kind, installed: got}
	}
	r := &recorder{}
	s.Runner = r
	return s, r
}

func TestDNFRemovalIsRefusedWhileOthersNeedIt(t *testing.T) {
	dir := fakeDNF(t, removalPlan([]string{"dnf5-plugins"}, nil))
	s, r := pageService(t)
	out, err := s.Execute(t.Context(), pagePlan(model.ProviderDNF, provider.Remove))
	if err == nil || err.Error() != "Other programs need this one (dnf5-plugins), so it was not removed." {
		t.Fatalf("err = %v", err)
	}
	if len(r.steps) != 0 {
		t.Fatalf("the removal ran anyway: %v", r.steps)
	}
	if out != "" {
		t.Errorf("output = %q, want none for one name", out)
	}
	if calls := dnfCalls(t, dir); calls != "dnf remove --assumeno gnupg2\n" {
		t.Errorf("dnf was asked: %q", calls)
	}
}

func TestDNFRemovalOfOnlyUnusedDependenciesGoesOn(t *testing.T) {
	fakeDNF(t, removalPlan(nil, []string{"perl", "files"}))
	s, r := pageService(t)
	if _, err := s.Execute(t.Context(), pagePlan(model.ProviderDNF, provider.Remove)); err != nil {
		t.Fatalf("err = %v, want the removal to go on", err)
	}
	if len(r.steps) != 1 {
		t.Fatalf("steps = %d, want the removal to run", len(r.steps))
	}
}

func TestDNFRemovalIsRefusedWhenDNFCannotAnswer(t *testing.T) {
	dir := fakeDNF(t, "Transaction failed: cannot write to /var/lib/rpm")
	s, r := pageService(t)
	_, err := s.Execute(t.Context(), pagePlan(model.ProviderDNF, provider.Remove))
	if err == nil || err.Error() != "The Store could not check what else this would remove, so nothing was removed. Try again." {
		t.Fatalf("err = %v", err)
	}
	if len(r.steps) != 0 {
		t.Fatalf("the removal ran without a plan: %v", r.steps)
	}
	if calls := dnfCalls(t, dir); calls != "dnf remove --assumeno gnupg2\n" {
		t.Errorf("dnf was asked: %q", calls)
	}
}

func TestDNFRemovalOfFourOthersNamesThemAllInTheOutput(t *testing.T) {
	fakeDNF(t, removalPlan([]string{"dnf5-plugins", "koji", "python3-gpg", "python3-dnf"}, nil))
	s, r := pageService(t)
	out, err := s.Execute(t.Context(), pagePlan(model.ProviderDNF, provider.Remove))
	if err == nil || err.Error() != "Other programs need this one, so it was not removed." {
		t.Fatalf("err = %v", err)
	}
	if len(r.steps) != 0 {
		t.Fatalf("the removal ran anyway: %v", r.steps)
	}
	if out != "Needed by: dnf5-plugins, koji, python3-gpg, python3-dnf\n" {
		t.Errorf("output = %q, want every name", out)
	}
}

func TestDNFRemovalCancelledDuringTheCheck(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\nprintf 'dnf %s\\n' \"$*\" >> '" + filepath.Join(dir, "calls") + "'\nexec sleep 30\n"
	if err := os.WriteFile(filepath.Join(dir, "dnf"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	s, r := pageService(t)
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		time.Sleep(300 * time.Millisecond)
		cancel()
	}()
	started := time.Now()
	_, err := s.Execute(ctx, pagePlan(model.ProviderDNF, provider.Remove))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want the cancellation", err)
	}
	if len(r.steps) != 0 {
		t.Fatalf("the removal ran: %v", r.steps)
	}
	if time.Since(started) > 10*time.Second {
		t.Fatalf("the check outlived the cancellation by %v", time.Since(started))
	}
}

func TestRemovalOnlyAskedOfDNF(t *testing.T) {
	for _, test := range []struct {
		kind model.ProviderKind
		op   provider.Operation
	}{
		{model.ProviderDNF, provider.Install},
		{model.ProviderDNF, provider.Update},
		{model.ProviderPacman, provider.Remove},
		{model.ProviderXBPS, provider.Remove},
		{model.ProviderFlatpak, provider.Remove},
	} {
		dir := fakeDNF(t, removalPlan([]string{"dnf5-plugins"}, nil))
		s, r := pageService(t)
		_, err := s.Execute(t.Context(), pagePlan(test.kind, test.op))
		if err != nil {
			t.Fatalf("%s %s: err = %v", test.kind, test.op, err)
		}
		if len(r.steps) != 1 {
			t.Fatalf("%s %s: steps = %d, want it to run", test.kind, test.op, len(r.steps))
		}
		if calls := dnfCalls(t, dir); calls != "" {
			t.Errorf("%s %s: asked dnf anyway: %q", test.kind, test.op, calls)
		}
	}
}
