package web

import (
	"strings"
	"testing"
)

func TestQueryTakesTheWordsFromTheMessage(t *testing.T) {
	for message, want := range map[string]string{
		"search the web for desk suppliers in Calgary":          "desk suppliers in Calgary",
		"Search online for desk suppliers in Calgary.":          "desk suppliers in Calgary",
		"please search for desk suppliers on the internet":      "desk suppliers",
		"can you look up GST rate Alberta online?":              "GST rate Alberta",
		"Could you please find standing desks on the web":       "standing desks",
		"google VoIP phones for a small office":                 "VoIP phones for a small office",
		"search the internet about CalDAV":                      "CalDAV",
		"today search the web for printer leasing":              "printer leasing",
		"search the web: how to renew a passport":               "how to renew a passport",
		"search the web for desks " + strings.Repeat("a ", 200): "desks " + strings.TrimSpace(strings.Repeat("a ", 97)),
	} {
		got, ok := Query(message)
		if !ok || got != want {
			t.Errorf("Query(%.60q) = %q, %v; want %q", message, got, ok, want)
		}
	}
}

func TestQueryLeavesOtherMessagesAlone(t *testing.T) {
	for _, message := range []string{
		"how do I search the web", "search the wiki for leave", "find the contract", "did Sara google it",
		"search my files for the invoice", "look up Sara's number", "what did I find online yesterday",
		"search the web", "google calendar is not syncing", "find the file about our online shop",
	} {
		if got, ok := Query(message); ok {
			t.Errorf("Query(%q) = %q, want no search", message, got)
		}
	}
}
