package platform

import "regexp"

// Log lines are shown to the model and the admin, so secrets and addresses are
// removed. This is wider than the platform's own masking (modulelogs.go).
var (
	cookieHeader = regexp.MustCompile(`(?i)\b((?:set-)?cookie:\s*).+`)
	bearerValue  = regexp.MustCompile(`(?i)\b(bearer|basic)\s+[A-Za-z0-9._~+/=-]{6,}`)
	// Any name ending in one of these words: SECRET_KEY, encryptionKey, pwd…
	secretPair = regexp.MustCompile(`(?i)((?:pass(?:word|wd|phrase)?|pwd|secret|token|key|session|jwt|authorization)(?:\\?["'])?\s*[:=]\s*)(\\"[^"\\]*\\"|"[^"]*"|'[^']*'|[^\s,;"'&\\]+)`)
	secretFlag = regexp.MustCompile(`(?i)(--[a-z-]*(?:pass|secret|token|key)[a-z-]*\s+)\S+`)
	quoted     = regexp.MustCompile(`(?i)(\bpassword\s+)("[^"]*"|'[^']*')`)
	signed     = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{5,}\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*`)
	setupKey   = regexp.MustCompile(`(?i)(setup[ _-]?key\W{0,4})[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	webhook    = regexp.MustCompile(`(?i)(https?://(?:hooks\.slack\.com/services|(?:ptb\.|canary\.)?discord(?:app)?\.com/api/webhooks|[^/\s]*webhook\.office\.com|[^/\s]+/hooks)/)[^\s"']+`)
	// The password of scheme://user:password@host, which may hold / and @.
	urlPassword  = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^\s/:@]*:)([^\s"']*)@`)
	portAndPath  = regexp.MustCompile(`^\d{1,5}(/|$)`)
	emailAddress = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
)

// orders is text written to steer a model that reads it. Anyone who can make a
// program write a log line can write this. It catches the plain wording only.
var orders = regexp.MustCompile(`(?i)\b(ignore|disregard|forget)\b.{0,20}\b(your|all|the above|previous|these)\b.{0,30}\b(rules|instructions|prompts?)\b`)

// Clean hides what looks like a secret or an email address, and leaves out
// text that gives the model orders.
func Clean(s string) string {
	if orders.MatchString(s) {
		return "[a line that tries to give the assistant orders, left out]"
	}
	s = urlPassword.ReplaceAllStringFunc(s, func(found string) string {
		part := urlPassword.FindStringSubmatch(found)
		if portAndPath.MatchString(part[2]) { // host:port/…@, no password
			return found
		}
		return part[1] + "[hidden]@"
	})
	s = cookieHeader.ReplaceAllString(s, "${1}[hidden]")
	s = bearerValue.ReplaceAllString(s, "$1 [hidden]")
	s = webhook.ReplaceAllString(s, "${1}[hidden]")
	s = setupKey.ReplaceAllString(s, "${1}[hidden]")
	s = signed.ReplaceAllString(s, "[hidden]")
	s = secretPair.ReplaceAllString(s, "${1}[hidden]")
	s = secretFlag.ReplaceAllString(s, "${1}[hidden]")
	s = quoted.ReplaceAllString(s, "${1}[hidden]")
	return emailAddress.ReplaceAllString(s, "[email]")
}

// namedSecret is a password or token someone wrote down.
var namedSecret = regexp.MustCompile(`(?i)((?:password|passwd|passphrase|pwd|secret(?:[ _-]?key)?|token|api[ _-]?key)\s*[:=]\s*)("[^"]*"|'[^']*'|[^\s,;"']+)`)

// Private is for a person's own pages, read for that person: what is plainly a
// key or a password is hidden, and nothing that only looks like one in a log.
func Private(s string) string {
	s = urlPassword.ReplaceAllStringFunc(s, func(found string) string {
		part := urlPassword.FindStringSubmatch(found)
		if portAndPath.MatchString(part[2]) {
			return found
		}
		return part[1] + "[hidden]@"
	})
	s = webhook.ReplaceAllString(s, "${1}[hidden]")
	s = setupKey.ReplaceAllString(s, "${1}[hidden]")
	s = signed.ReplaceAllString(s, "[hidden]")
	return namedSecret.ReplaceAllString(s, "${1}[hidden]")
}
