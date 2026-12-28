package i18n

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The reasons a person can meet when something fails. Each is a key in the
// desktop's catalog, so it may stand in the source only inside T or Tf.
var reasons = []string{
	"Switch to another lockscreen in Ryoku Settings before removing this one",
	"the catalogue changed during installation. Refresh Ryostore and try again",
	"%s/%s has been retired from RyoStore",
	"%s offerings have been retired from RyoStore",
	"%s: the core part comes with every part and is not installed alone",
	"%s no longer offers any of its installed parts; install a part or the whole item",
	"%s is not split into parts; remove the whole item",
	"%s: the core part goes only with the whole item",
	"%s: part %q is not installed",
	"%s: the full desktop uses every part; remove the desktop part first",
	"%s/%s: written for %s, not %s: %s",
	"%s/%s: written for %s, not %s",
	"%s/%s: not available on this system: %s",
	"%s/%s: downloads are paused: %s",
	"%s/%s: downloads are paused",
	"%s/%s is already installed from %s; remove it first",
	"untracked existing installation %s; left in place",
	"existing installation differs from its receipt; left in place",
	"%s is not installed",
	"flatpak is not installed",
	"%s is not installed from Flathub",
	"could not list installed applications: %v",
	"could not install %s: %v",
	"could not update %s: %v",
	"could not remove %s: %v",
	"the core lockscreen fallback is not removable",
	"Omarchy plugins are available only while Nomarchy is active",
	"you already have a rice called %s: rename or delete yours first",
	"you changed %s after installing it: save yours under another name, remove this one, then install it again",
	"the %s subshell ships with Ryoku",
	"%s still has a legacy installation from another source; migrate or remove it first",
	"%s downloads are paused: %s",
	"%s: legacy migration failed; original installation retained: %w",
	"%s still has a legacy installation; migrate or remove it before installing another copy",
	"%s is migrated, but the shells index was not rebuilt: %w",
	"%s/%s is installed, but the shells index was not rebuilt: %w",
	"the %s subshell ships with Ryoku and cannot be removed",
	"the %s %s ships with the shell",
	"the %s %s ships with the shell and is not removable",
	"%s is no longer managed by RyoStore; use its package manager to remove %s",
	"installed files differ from their receipt; left in place",
	"%s registry is unreachable",
	"installed files changed during migration; left in place",
	"%s supplies independent components, not a full subshell preset",
	"subshells/%s: written for %s, not %s",
	"subshell %q is not installed",
	"%q is not installed",
	"%s has no preset %q",
	"%s: preset component %q cannot be selected",
	"there is no previous look to restore",
	"%s cannot come from a store you added",
	"a store address is needed",
	"the store address is not valid",
	"the store address is not valid: %v",
	"the store address may not carry a user name, query or fragment",
	"the store address has no host",
	"plain http is allowed only on this computer (127.0.0.1); use https",
	"a file address must be file:///absolute/path",
	"a file address must name an absolute folder",
	"the store address must start with https://",
	"a store name is 1 to %d characters with no control characters or edge spaces",
	"the %s store is turned off",
	"the %s store does not serve %s",
	"that is an official store; it is always on",
	"%s is already added as %s",
	"the %s source is official and cannot be removed",
	"the %s source is official and always on",
	"%s cannot be applied directly",
	"remove the full %s subshell instead of a single component",
	"%s is not available on this host",
	"multiple active installations of %s; manage duplicate entries with nix profile",
	"%s is already installed in your Nix profile",
	"no matching upstream Nix profile entry for %s",
	"%s is not available on this system",
	"community listing is no longer available",
}

func TestEveryReasonIsLookedUp(t *testing.T) {
	var source strings.Builder
	for _, root := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			b, err := os.ReadFile(path)
			source.Write(b)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	all := source.String()
	for _, reason := range reasons {
		quoted := strconv.Quote(reason)
		found := strings.Count(all, quoted)
		wrapped := strings.Count(all, "i18n.T("+quoted) + strings.Count(all, "i18n.Tf("+quoted)
		if found == 0 || found != wrapped {
			t.Errorf("%s: stands %d times, looked up %d times", quoted, found, wrapped)
		}
	}
}
