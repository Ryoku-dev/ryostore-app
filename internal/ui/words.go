package ui

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Ryoku-dev/ryostore-app/internal/i18n"
)

// translated says whether a catalog other than English is in force.
func translated() bool { return len(i18n.Table()) > 0 }

// count picks the sentence for one or for many; both arrive translated.
func count(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return fmt.Sprintf(many, n)
}

func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

func lowerFirst(s string) string {
	_, n := utf8.DecodeRuneInString(s)
	return strings.ToLower(s[:n]) + s[n:]
}

// originWord and categoryWord say, where they are drawn, values the program
// also compares.
func originWord(origin string) string {
	switch origin {
	case "Original":
		return i18n.T("Original")
	case "Upstream":
		return i18n.T("Upstream")
	}
	return origin
}

func categoryWord(category string) string {
	switch category {
	case "Application":
		return i18n.T("Application")
	case "Internet":
		return i18n.T("Internet")
	case "Communication":
		return i18n.T("Communication")
	case "Audio":
		return i18n.T("Audio")
	case "Video":
		return i18n.T("Video")
	case "Graphics":
		return i18n.T("Graphics")
	case "Gaming":
		return i18n.T("Gaming")
	case "Office":
		return i18n.T("Office")
	case "Development":
		return i18n.T("Development")
	case "System":
		return i18n.T("System")
	case "Utilities":
		return i18n.T("Utilities")
	}
	return category
}
