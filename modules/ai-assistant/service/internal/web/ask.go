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
	lead = regexp.MustCompile(`(?i)^(?:[\s,.;:-]*\b(?:please|can you|could you|will you|would you|today|tonight|tomorrow|also|and|then|now|hey)\b)*[\s,.;:-]*`)
	// "search the web for X"
	front = regexp.MustCompile(`(?i)^(?:search|look)(?:\s+on)?(?:\s+the)?\s+(?:web|internet|online)\b(?:\s+(?:for|about))?[\s:,-]*(.+)$`)
	// "look up X online"
	back = regexp.MustCompile(`(?i)^(?:search\s+for|search|look\s+up|find)\s+(.+?)\s+(?:online|(?:on|in)\s+the\s+(?:web|internet))(?:[\s,]+please)?[\s.?!]*$`)
	// "google X", but not a word about one of Google's own programs.
	google = regexp.MustCompile(`(?i)^google\s+(.+)$`)
	theirs = regexp.MustCompile(`(?i)^(calendar|drive|docs|sheets|mail|workspace|meet|maps|chrome|account)\b`)
)

// Query is the words to search the web for, when the message asks for that in
// so many words.
func Query(message string) (string, bool) {
	text := lead.ReplaceAllString(strings.Join(strings.Fields(message), " "), "")
	words := ""
	if m := front.FindStringSubmatch(text); m != nil {
		words = m[1]
	} else if m := back.FindStringSubmatch(text); m != nil {
		words = m[1]
	} else if m := google.FindStringSubmatch(text); m != nil && !theirs.MatchString(m[1]) {
		words = m[1]
	}
	if r := []rune(words); len(r) > MaxWords {
		words = string(r[:MaxWords])
	}
	words = strings.Trim(words, " .?!,;:")
	return words, words != ""
}
