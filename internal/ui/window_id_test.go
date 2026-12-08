package ui

import (
	"os"
	"strings"
	"testing"
)

// The compositor rules, the dock and the launcher all find the window by this
// id, so the desktop entry has to name the same class the window sets.
func TestDesktopEntryNamesTheWindowClass(t *testing.T) {
	entry, err := os.ReadFile("../../packaging/dev.ryoku.Ryostore.desktop")
	if err != nil {
		t.Fatal(err)
	}
	want := "StartupWMClass=" + WindowAppID
	if !strings.Contains(string(entry), want+"\n") {
		t.Fatalf("desktop entry must carry %q", want)
	}
}
