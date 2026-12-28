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

// managerJob is a change the store asked a package manager to make, whatever the
// outcome. startJobs marks its own timeout on these alone, and a desktop item is
// not one, so an item over the limit keeps its own error text.
func managerJob(j *job) bool {
	return j != nil && j.entry == nil && (j.plan != nil || strings.HasPrefix(j.key, "gpk:"))
}

// systemJob is a manager change that ended in an error. Desktop items and bundles
// write their own messages and keep them.
func systemJob(j *job) bool {
	return j != nil && j.err != nil && managerJob(j)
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
	lines := append(lowerLines(output), lowerLines(errText)...)
	downloading := downloadRow(lines)
	upToWindow, pastWindow := windowCut(output, errText)
	switch {
	case errors.Is(j.err, errJobLimit):
		// the Store walked away while the manager was still working, so no line of
		// that log explains the failure, and nothing was named stopped but the wait
		if j.verb == "remove" {
			return i18n.T("This took longer than 30 minutes, so the Store stopped waiting."), false, true
		}
		return i18n.T("This took longer than 30 minutes, so the Store stopped waiting. Parts of it may already be on this computer."), false, true
	case strings.Contains(hay, "error creating textual authentication agent"):
		return i18n.T("Ryoku's password window is not running, so nobody could be asked. Log out and in again, then try once more."), false, true
	case strings.Contains(hay, "couldn't reach ") && strings.Contains(hay, "dial tcp"):
		// gpk's own words for an AUR lookup that never opened a socket. It is not
		// "couldn't reach pacman: exit status 1", which also means no such package.
		return i18n.T("The download failed. Check your internet connection, then try again."), false, true
	case strings.Contains(hay, "request dismissed") && windowStopped(pastWindow):
		if changedBefore(upToWindow) {
			if j.verb == "update" {
				return i18n.Tf("You closed the password window, so %s was not updated. Parts it needs may already be on this computer.", j.name), true, true
			}
			return i18n.Tf("You closed the password window, so %s was not installed. Parts it needs may already be on this computer.", j.name), true, true
		}
		return i18n.T("You closed the password window. Nothing was changed."), true, true
	case strings.Contains(hay, "not authorized") && strings.Contains(hay, "error executing command as another user") && windowStopped(pastWindow):
		if changedBefore(upToWindow) {
			if j.verb == "update" {
				return i18n.Tf("The password was not accepted or the window was closed, so %s was not updated. Parts it needs may already be on this computer.", j.name), false, true
			}
			return i18n.Tf("The password was not accepted or the window was closed, so %s was not installed. Parts it needs may already be on this computer.", j.name), false, true
		}
		return i18n.T("The password was not accepted or the window was closed. Nothing was changed. Try again when you are ready."), false, true
	case strings.Contains(hay, "db.lck") || strings.Contains(hay, "unable to lock database"):
		// never the line saying to delete the lock file: it shows the sentence alone
		return i18n.T("Another install or update is running. Let it finish, then try again."), false, true
	case downloading != "":
		return downloading, false, true
	case strings.Contains(hay, "exists in filesystem"):
		return fileRow(j.name, j.verb, lines) + "\n" + namingLine(errText, output, "exists in filesystem"), false, true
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

// lowerLines is a manager's log ready to read: trimmed, empty lines gone, lowercase.
func lowerLines(s string) []string {
	lines := trimmedLines(s)
	for i, line := range lines {
		lines[i] = strings.ToLower(line)
	}
	return lines
}

// windowCut cuts the log at the last line saying a password window closed. gpk
// repeats those words in the error text, so the printed log decides first: a window
// named only in the error text came after everything printed.
func windowCut(output, errText string) (before, after []string) {
	lines := lowerLines(output)
	cut := lastWindow(lines)
	if cut < 0 {
		lines = append(lines, lowerLines(errText)...)
		cut = lastWindow(lines)
	}
	if cut < 0 {
		return lines, nil
	}
	return lines[:cut], lines[cut+1:]
}

// lastWindow is the last line naming a closed password window, -1 for none.
func lastWindow(lines []string) int {
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.Contains(lines[i], "request dismissed") || strings.Contains(lines[i], "not authorized") {
			return i
		}
	}
	return -1
}

// windowStopped says the closed window is what stopped the job. yay also asks for a
// password just to mark a part as a dependency, and goes on when it is closed, so a
// makepkg step, a transaction step or a closing line after the window means the
// window was not the trouble.
func windowStopped(after []string) bool {
	for _, line := range after {
		if strings.HasPrefix(line, "==> making package") || strings.HasPrefix(line, "==> starting ") ||
			changedStep.MatchString(line) || isClosing(line) {
			return false
		}
	}
	return true
}

// closingHeads open pacman's own summary of why the transaction stopped; its bracket
// holds the reason. A per-server line only says it asked the next server.
var closingHeads = []string{
	"error: failed to commit transaction (",
	"error: failed to prepare transaction (",
	"error: failed to init transaction (",
	"error: failed to synchronize all databases (",
}

func isClosing(line string) bool {
	for _, head := range closingHeads {
		if strings.HasPrefix(line, head) {
			return true
		}
	}
	return false
}

// closingReason is the bracket of the LAST such line, "" when there is none.
func closingReason(lines []string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		for _, head := range closingHeads {
			if rest, ok := strings.CutPrefix(lines[i], head); ok {
				reason, _, _ := strings.Cut(rest, ")")
				return strings.TrimSpace(reason)
			}
		}
	}
	return ""
}

// downloadRow is what the download lines prove, "" when they prove nothing. Only
// pacman's closing line says the download is where the job stopped.
func downloadRow(lines []string) string {
	switch closingReason(lines) {
	case "failed to retrieve some files", "download library error", "invalid url for server":
		if onlyMissingFiles(lines) {
			return i18n.T("This computer's package list is out of date. Update your computer first, then try again.")
		}
		return i18n.T("The download failed. Check your internet connection, then try again.")
	}
	// without a closing line a name nothing resolved is still the connection, unless
	// a build started after it and went on without that file
	for i, line := range lines {
		if !strings.Contains(line, "could not resolve host") {
			continue
		}
		for _, later := range lines[i+1:] {
			if strings.HasPrefix(later, "==> starting ") {
				return ""
			}
		}
		return i18n.T("The download failed. Check your internet connection, then try again.")
	}
	return ""
}

// onlyMissingFiles says every server that refused the file had already dropped it,
// so the list on this computer is what is old rather than the connection.
func onlyMissingFiles(lines []string) bool {
	seen := false
	for _, line := range lines {
		if !strings.Contains(line, "failed retrieving file") {
			continue
		}
		seen = true
		if !strings.Contains(line, "returned error: 404") {
			return false
		}
	}
	return seen
}

// fileRow is a package that brings a file already on this computer. When a step of
// the same transaction went in ahead of that line, parts may already be there.
func fileRow(name, verb string, lines []string) string {
	ahead := changedBefore(linesUpTo(lines, "exists in filesystem"))
	if verb == "update" {
		if ahead {
			return i18n.Tf("%s brings a file that is already on this computer, so it was not updated. Parts it needs may already be on this computer.", name)
		}
		return i18n.Tf("%s brings a file that is already on this computer, so it was not updated.", name)
	}
	if ahead {
		return i18n.Tf("%s brings a file that is already on this computer, so it was not installed. Parts it needs may already be on this computer.", name)
	}
	return i18n.Tf("%s brings a file that is already on this computer, so it was not installed.", name)
}

// linesUpTo cuts the log at the first line carrying sub.
func linesUpTo(lines []string, sub string) []string {
	for i, line := range lines {
		if strings.Contains(line, sub) {
			return lines[:i]
		}
	}
	return lines
}

// changedBefore says these lines moved the system; a password window may then not
// promise that nothing was changed.
func changedBefore(lines []string) bool {
	for _, line := range lines {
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
	var needs provider.NeedsOthersError
	var unchecked provider.UncheckedRemovalError
	if errors.As(err, &notThere) || errors.As(err, &needs) || errors.As(err, &unchecked) {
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
		// last line, not a reason: an error line opens with "error:", makepkg's
		// with "==> error:"
		if strings.HasPrefix(strings.TrimPrefix(strings.ToLower(l), "==> "), "error:") {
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
