package ui

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"
	"github.com/Ryoku-dev/ryostore-app/internal/provider"
)

// failure.go says a failed system job in plain words. The raw error stays in
// j.err and in the state file; it is only no longer shown.

// systemJob is a change the store asked a package manager to make. Desktop
// items and bundles write their own messages and keep them.
func systemJob(j *job) bool {
	return j != nil && j.err != nil && j.entry == nil && (j.plan != nil || strings.HasPrefix(j.key, "gpk:"))
}

// exitTail is the shell noise an exec error ends with.
var exitTail = regexp.MustCompile(`(?i)\s*exit (status )?\d+\s*$`)

// everExit shows a manager really ran and failed, rather than the store
// writing a clean sentence before one started.
var everExit = regexp.MustCompile(`(?i)\bexit (status )?\d+`)

// changedStep is a pacman or yay line that moved the system: the transaction
// count is ahead of the word. makepkg's "==> Installing missing dependencies"
// and friends open with "==>", come before the password window, and change
// nothing, so the word must begin the line.
var changedStep = regexp.MustCompile(`(?i)^(\(\s*\d+\s*/\s*\d+\)\s*)?(installing|upgrading|downgrading|removing)\s`)

// reported is pkexec's own log line; it is never the reason and never shown.
func reported(line string) bool {
	return strings.Contains(strings.ToLower(line), "incident has been reported")
}

func clipLine(line string) string {
	if len(line) > 180 {
		return line[:177] + "..."
	}
	return line
}

func trimmedLines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// jobFailure turns a failed system job into the approved sentence. quiet marks
// the dismissed password window, which is not a failure: no heading, no bad
// colour. shown=false means the message came from before any package manager
// started, or is already plain, so it stays as it is.
func jobFailure(j *job) (sentence string, quiet, shown bool) {
	if !systemJob(j) {
		return "", false, false
	}
	errText, output := errorText(j.err), j.output
	hay := strings.ToLower(errText + "\n" + output)
	switch {
	case strings.Contains(hay, "error creating textual authentication agent"):
		return i18n.T("Ryoku's password window is not running, so nobody could be asked. Log out and in again, then try once more."), false, true
	case strings.Contains(hay, "request dismissed"):
		if changedBefore(output + "\n" + errText) {
			return i18n.Tf("You closed the password window, so %s was not installed. Parts it needs may already be on this computer.", j.name), true, true
		}
		return i18n.T("You closed the password window. Nothing was changed."), true, true
	case strings.Contains(hay, "not authorized") && strings.Contains(hay, "error executing command as another user"):
		if changedBefore(output + "\n" + errText) {
			return i18n.Tf("The password was not accepted or the window was closed, so %s was not installed. Parts it needs may already be on this computer.", j.name), false, true
		}
		return i18n.T("The password was not accepted or the window was closed. Nothing was changed. Try again when you are ready."), false, true
	case strings.Contains(hay, "db.lck") || strings.Contains(hay, "unable to lock database"):
		// never the line saying to delete the lock file: it shows the sentence alone
		return i18n.T("Another install or update is running. Let it finish, then try again."), false, true
	case (strings.Contains(hay, "failed retrieving file") || strings.Contains(hay, "failed to retrieve some files")) && strings.Contains(hay, "error: 404"):
		return i18n.T("This computer's package list is out of date. Update your computer first, then try again."), false, true
	case strings.Contains(hay, "download library error") || strings.Contains(hay, "could not resolve host"):
		return i18n.T("The download failed. Check your internet connection, then try again."), false, true
	case strings.Contains(hay, "exists in filesystem"):
		return i18n.Tf("%s brings a file that is already on this computer, so nothing was installed.", j.name) + "\n" + namingLine(errText, output, "exists in filesystem"), false, true
	case strings.Contains(hay, "are in conflict") || strings.Contains(hay, "conflicting dependencies"):
		return i18n.Tf("%s cannot be installed beside another package you have.", j.name) + "\n" + namingLine(errText, output, "are in conflict", "conflicting dependencies", "conflicts with"), false, true
	case strings.Contains(hay, "breaks dependency"):
		// only a removal is "other programs need it"; an install that breaks a
		// dependency is the same beside-each-other trouble as row 8
		if j.verb == "remove" {
			return i18n.Tf("Other programs need %s, so it was not removed.", j.name) + "\n" + namingLine(errText, output, "breaks dependency"), false, true
		}
		return i18n.Tf("%s cannot be installed beside another package you have.", j.name) + "\n" + namingLine(errText, output, "breaks dependency"), false, true
	}
	if beforeManager(j.err, errText, output) {
		return "", false, false
	}
	line, ok := lastLine(errText, output)
	if !ok {
		return "", false, false
	}
	return i18n.T("The package manager stopped with an error. Its last line was:") + "\n" + line, false, true
}

// changedBefore says the output moved the system ahead of the cancel; the
// dismissal lines may then not promise that nothing was changed.
func changedBefore(hay string) bool {
	for _, line := range strings.Split(strings.ToLower(hay), "\n") {
		if strings.Contains(line, "request dismissed") || strings.Contains(line, "not authorized") {
			return false
		}
		if changedStep.MatchString(line) {
			return true
		}
	}
	return false
}

// beforeManager recognises a store message written before any package manager
// spoke, and STO-7's plain sentence, so they stay exactly as they are.
func beforeManager(err error, errText, output string) bool {
	if errors.Is(err, context.Canceled) {
		return true
	}
	var notThere provider.NotInstalledError
	if errors.As(err, &notThere) {
		return true
	}
	if strings.TrimSpace(output) != "" {
		return false
	}
	return !everExit.MatchString(errText)
}

// namingLine picks the line that carries the blame for rows 7 to 9; the first
// pattern that lands names it.
func namingLine(errText, output string, patterns ...string) string {
	lines := append(trimmedLines(output), trimmedLines(errText)...)
	for _, p := range patterns {
		for _, line := range lines {
			if reported(line) || strings.HasPrefix(strings.ToLower(line), "[*]") {
				continue
			}
			if strings.Contains(strings.ToLower(line), p) {
				return clipLine(line)
			}
		}
	}
	return ""
}

// lastLine is row 10's reason: an error line counts before the last line, a
// xbps progress line is never the reason, and pkexec's report line is skipped.
func lastLine(errText, output string) (string, bool) {
	lines := trimmedLines(output)
	for i := len(lines) - 1; i >= 0; i-- {
		l := lines[i]
		if reported(l) || strings.HasPrefix(strings.ToLower(l), "[*]") {
			continue
		}
		// "Errors occurred, no packages were upgraded." is pacman's standing
		// last line, not a reason: an error line opens with "error:"
		if strings.HasPrefix(strings.ToLower(l), "error:") {
			return clipLine(l), true
		}
	}
	for i := len(lines) - 1; i >= 0; i-- {
		if l := lines[i]; !reported(l) && !strings.HasPrefix(strings.ToLower(l), "[*]") {
			return clipLine(l), true
		}
	}
	t := strings.TrimSpace(exitTail.ReplaceAllString(strings.TrimSpace(errText), ""))
	t = strings.TrimRight(t, " :,")
	return t, t != "" && !reported(t)
}
