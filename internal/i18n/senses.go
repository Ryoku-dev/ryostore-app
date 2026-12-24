package i18n

// Words this app means differently from the shared catalog's plain entry. The
// part after the \u0004 names the sense; it is never shown.
var senses = map[string]string{
	"Graphics": "Graphics\u0004category",
	"Play":     "Play\u0004game",
	"Ports":    "Ports\u0004themes",
}
