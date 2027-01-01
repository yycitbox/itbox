package app

import (
	"strings"
	"testing"
)

func TestAskingForAWikiPage(t *testing.T) {
	for question, want := range map[string]wikiPage{
		"make a wiki page for me under IT name it solutions and put Hello to it":    {Title: "Solutions", Under: "IT", Text: "Hello"},
		"create a wiki page called Holiday rules":                                   {Title: "Holiday rules"},
		"add a wiki page under HR titled Parking that says Park behind the office.": {Title: "Parking", Under: "HR", Text: "Park behind the office."},
		"Can you write a wiki page about how to request leave?":                     {Title: "How to request leave", About: "how to request leave"},
		"please create a new page in the wiki named VPN setup":                      {Title: "VPN setup"},
	} {
		got, ok := pageAsked(question)
		if !ok || got != want {
			t.Errorf("%q: %+v %v", question, got, ok)
		}
	}
	for _, question := range []string{
		"how do I make a wiki page?", "what does the wiki page about leave say?", "delete the wiki page Parking",
		"make a task to update the wiki", "show me the wiki page",
	} {
		if got, ok := pageAsked(question); ok {
			t.Errorf("%q taken as a new page: %+v", question, got)
		}
	}
}

// The card is all that happens: nothing is written.
func TestAWikiPageIsOfferedNotSaved(t *testing.T) {
	f, state := staffed(t)
	status, events := f.staffAsk("staff", "make a wiki page under IT called Solutions and put Hello in it")
	if status != 200 || kinds(events) != "offer done" {
		t.Fatalf("%d %s %v", status, kinds(events), events)
	}
	page := events[0]["page"].(map[string]any)
	if page["title"] != "Solutions" || page["under"] != "IT" || page["text"] != "Hello" {
		t.Fatalf("%v", page)
	}
	for _, seen := range state.Seen {
		if !strings.HasPrefix(seen, "GET ") {
			t.Errorf("asked %s", seen)
		}
	}
}

func TestAWikiPageAboutSomethingIsDrafted(t *testing.T) {
	f, _ := staffed(t)
	f.replies = []string{"Ask your manager. Notice: [fill in]."}
	_, events := f.staffAsk("staff", "write a wiki page about how to request leave")
	if kinds(events) != "offer done" {
		t.Fatalf("%s %v", kinds(events), events)
	}
	if text := events[0]["page"].(map[string]any)["text"]; text != "Ask your manager. Notice: [fill in]." {
		t.Fatalf("%v", text)
	}
}

func TestNoWikiNoCard(t *testing.T) {
	f, state := staffed(t)
	state.Staff.Denied = []string{"wiki"}
	f.replies = []string{`{"kind":"work"}`, enough, "You can't."}
	_, events := f.staffAsk("staff", "make a wiki page called Secrets")
	if strings.Contains(kinds(events), "offer") {
		t.Fatalf("%s %v", kinds(events), events)
	}
}
