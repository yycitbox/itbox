package platform

import "regexp"

// Log lines are shown to the model and the admin. The first three patterns are
// the platform's own (modulelogs.go); addresses are removed as well.
var (
	bearerValue  = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{6,}`)
	secretPair   = regexp.MustCompile(`(?i)((?:pass(?:word|wd)?|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|setup[_-]?key|authorization)["']?\s*[:=]\s*)("[^"]*"|'[^']*'|[^\s,;"'&]+)`)
	secretFlag   = regexp.MustCompile(`(?i)(--[a-z-]*(?:pass|secret|token|key)[a-z-]*\s+)\S+`)
	urlPassword  = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^\s/:@]*:)[^\s/@]+@`)
	emailAddress = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
)

func Clean(s string) string {
	s = urlPassword.ReplaceAllString(s, "${1}[hidden]@")
	s = bearerValue.ReplaceAllString(s, "$1 [hidden]")
	s = secretPair.ReplaceAllString(s, "${1}[hidden]")
	s = secretFlag.ReplaceAllString(s, "${1}[hidden]")
	return emailAddress.ReplaceAllString(s, "[email]")
}
