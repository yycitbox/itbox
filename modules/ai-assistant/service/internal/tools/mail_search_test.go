package tools

import (
	"slices"
	"strings"
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

func mailbox() *fakeplatform.State {
	state := desk()
	state.Staff.Running["email"] = true
	state.Staff.MailAccount = true
	state.Staff.Mail = []fakeplatform.Letter{
		{From: "Newsletter", Addr: "news@shop.test", Subject: "Weekly deals", Date: "2026-12-30T09:00:00Z", Snippet: "Everything for the office",
			Text: "Everything for the office, this week only."},
		{From: "Sara Lee", Addr: "sara@northwind.test", Subject: "Our offer", Date: "2026-12-29T09:00:00Z", Seen: true, Snippet: "Hello, as we discussed",
			Text: "Hello, as we discussed.\n\nWe can deliver the chairs for 85 dollars each, until 15 January.\n\nKind regards"},
		{From: "Ali Acme", Addr: "ali@acme.test", Subject: "Contract", Date: "2026-12-20T09:00:00Z", Seen: true, Snippet: "Please find it attached",
			Text: "Please find it attached.", Files: map[string]string{"lease.txt": "The lease contract ends on 2028-03-31."}},
	}
	return state
}

func TestMailSearchReadsTheWholeMessage(t *testing.T) {
	state := mailbox()
	found, err := Run(t.Context(), member(t, state), "mail_search", map[string]string{"words": "what price did Sara offer for the chairs?"})
	if err != nil {
		t.Fatal(err)
	}
	got := worded(found)
	has(t, got, "Sara Lee", "Our offer", "85 dollars")
	hasNot(t, got, "Weekly deals")
	// The page links to the message by its number.
	if found[0].Code != "mail_match" || found[0].Params["id"] != "2" {
		t.Errorf("%+v", found[0])
	}
	// Reading marks nothing and changes nothing.
	if slices.ContainsFunc(state.Seen, func(r string) bool { return !strings.HasPrefix(r, "GET ") }) {
		t.Error(state.Seen)
	}
}

func TestMailSearchReadsAttachments(t *testing.T) {
	got := staffRun(t, mailbox(), "mail_search", map[string]string{"words": "when does the attached lease contract end?"})
	has(t, got, "lease.txt", "2028-03-31", "Ali Acme")
}

func TestMailSearchSaysWhenNothingMatches(t *testing.T) {
	has(t, staffRun(t, mailbox(), "mail_search", map[string]string{"words": "parking permit"}), "No email")
	empty := mailbox()
	empty.Staff.MailAccount = false
	has(t, staffRun(t, empty, "mail_search", map[string]string{"words": "chairs"}), "not connected")
}

func TestMailSearchNeedsTheEmailFeature(t *testing.T) {
	state := mailbox()
	state.Staff.Denied = []string{"email"}
	hasNot(t, staffRun(t, state, "mail_search", map[string]string{"words": "chairs"}), "85 dollars", "Sara")
}
