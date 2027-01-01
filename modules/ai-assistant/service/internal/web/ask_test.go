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
		"I want you to search the web for desks":                "desks",
		"hi, search the web for desks":                          "desks",
		"this evening search the web for desks":                 "desks",
		"on Monday search the web for desks":                    "desks",
		"search for desks online in Calgary":                    "desks in Calgary",
		"search the web for !!g desks :fr":                      "g desks fr",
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

// With the Web button the whole message is searched for.
func TestWordsAreTheMessageWithoutTheSearchServiceSyntax(t *testing.T) {
	if got := Words("  !!g cabinet\nfactory <3 :fr? "); got != "g cabinet factory 3 fr" {
		t.Errorf("%q", got)
	}
	if got := Words(strings.Repeat("a", 300)); len(got) != MaxWords {
		t.Errorf("%d", len(got))
	}
}

func TestQueryLeavesOtherMessagesAlone(t *testing.T) {
	for _, message := range []string{
		"how do I search the web", "search the wiki for leave", "find the contract", "did Sara google it",
		"search my files for the invoice", "look up Sara's number", "what did I find online yesterday",
		"search the web", "google calendar is not syncing", "find the file about our online shop",
		// Each of these once went to public search engines.
		"Google sent us a letter about Acme's unpaid account, summarise it", "Google Ads invoice from March, where is it?",
		"google analytics password", "google VoIP phones", "find the email from Acme about their outage on the internet",
		"find the invoice Sara put online", "find out who is online", "search for files Sara shared online",
		"search internet contract in my files", "search web server notes in the wiki", "search the internet policy in the wiki",
		"look up who is online", "search for my contract online",
	} {
		if got, ok := Query(message); ok {
			t.Errorf("Query(%q) = %q, want no search", message, got)
		}
	}
}
