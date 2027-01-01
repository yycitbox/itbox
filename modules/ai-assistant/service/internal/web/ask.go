// Package web searches the public internet for the assistant. The words come
// from the message the person typed and from nowhere else, and no page it reads
// can be on this server or the office network.
package web

import (
	"regexp"
	"strings"
)

// MaxWords is the longest search, in characters.
const MaxWords = 200

var (
	// What may come before the request.
	lead = regexp.MustCompile(`(?i)^(?:[\s,.;:-]*\b(?:please|can you|could you|will you|would you|i want you to|i need you to|hi|hello|hey|today|tonight|tomorrow|this (?:morning|afternoon|evening)|in the (?:morning|afternoon|evening)|(?:on )?(?:next )?(?:monday|tuesday|wednesday|thursday|friday|saturday|sunday)|at|on|by|also|and|then|now)\b)*[\s,.;:-]*`)
	// "search the web for X". Without "for", "about" or a mark, "search internet
	// contract in my files" would go out too.
	front = regexp.MustCompile(`(?i)^(?:search|look)(?:\s+on)?(?:\s+the)?\s+(?:web|internet|online)\s*(?:\b(?:for|about)\b|[:,-])[\s:,-]*(.+)$`)
	// "look up X online", "find X on the web"
	back = regexp.MustCompile(`(?i)^(?:(?:search\s+for|look\s+up)\s+(.+?)\s+(?:online|(?:on|in)\s+the\s+(?:web|internet))|find\s+(.+?)\s+(?:on|in)\s+the\s+(?:web|internet))(\s+(?:in|near)\s+[^.?!]+?)?(?:[\s,]+please)?[\s.?!]*$`)
	// Words for the company's own things: such a message is not sent out unless
	// it begins by saying "search the web".
	company = regexp.MustCompile(`(?i)\b(my|our|files?|wiki|e-?mails?|invoices?|contracts?|contacts?|documents?|chats?|calendar|tasks?|meetings?|passwords?|who is)\b`)
)

// Words is a message as something to search for. The search service reads "!",
// ":" and "<" at the start of a word as orders to it, so those go.
func Words(message string) string {
	var all []string
	for _, w := range strings.Fields(message) {
		if w = strings.TrimLeft(w, "!:<?"); w != "" {
			all = append(all, w)
		}
	}
	words := strings.Join(all, " ")
	if r := []rune(words); len(r) > MaxWords {
		words = string(r[:MaxWords])
	}
	return strings.Trim(words, " .?!,;:")
}

// Query is the words to search the web for, when the message asks for that in
// so many words. Anything less sure is not sent: there is the Web button.
func Query(message string) (string, bool) {
	text := lead.ReplaceAllString(strings.Join(strings.Fields(message), " "), "")
	words := ""
	if m := front.FindStringSubmatch(text); m != nil {
		words = m[1]
	} else if m := back.FindStringSubmatch(text); m != nil {
		if found := m[1] + m[2]; !company.MatchString(found) {
			words = found + m[3]
		}
	}
	words = Words(words)
	return words, words != ""
}
