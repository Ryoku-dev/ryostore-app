package ui

import (
	"strings"
	"testing"
)

func TestNixInstallCommandInitCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name             string
		systemd, selinux bool
		mode             string
	}{
		{"Arch systemd", true, false, "--daemon"},
		{"Fedora SELinux", true, true, "--no-daemon"},
		{"Void runit", false, false, "--no-daemon"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := nixInstallCommand(tc.systemd, tc.selinux)
			if !strings.HasSuffix(cmd, " "+tc.mode) {
				t.Fatalf("wrong install mode: %s", cmd)
			}
		})
	}
}
