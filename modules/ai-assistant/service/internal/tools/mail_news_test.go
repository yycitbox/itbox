package tools

import (
	"testing"
	"time"

	"it-platform/ai/internal/fakeplatform"
)

func morning() *fakeplatform.State {
	ago := func(days int) string { return time.Now().AddDate(0, 0, -days).UTC().Format(time.RFC3339) }
	state := mailbox()
	state.Staff.Mail = []fakeplatform.Letter{
		{From: "Sara Lee", Addr: "sara@northwind.test", Subject: "Lunch on Friday", Date: ago(0), Text: "Are you free for lunch on Friday? Please tell me today."},
		{From: "Ali Acme", Addr: "ali@acme.test", Subject: "Paper order", Date: ago(2), Seen: true, Text: "Can you confirm the paper order?"},
		{From: "Ben", Addr: "ben@acme.test", Subject: "Minutes", Date: ago(2), Seen: true, Answered: true, Text: "The minutes of Monday."},
		{From: "Old", Addr: "old@acme.test", Subject: "Last month", Date: ago(40), Seen: true, Text: "A question from long ago?"},
		{From: "Shop", Addr: "no-reply@shop.test", Subject: "Your receipt", Date: ago(1), Seen: true, Text: "Thank you for your order."},
	}
	return state
}

func TestMailNewsSaysWhatIsNewAndWhatWaits(t *testing.T) {
	state := morning()
	found, err := Run(t.Context(), member(t, state), "mail_news", nil)
	if err != nil {
		t.Fatal(err)
	}
	got := worded(found)
	has(t, got, "NEW, unread: email from Sara Lee", "free for lunch", "not answered: email from Ali Acme", "confirm the paper order")
	// A small model miscounts, so it is told.
	has(t, got, "Exactly 1 of the emails below are new", "other 1 were already read")
	// Answered, old and automatic mail waits for nobody.
	hasNot(t, got, "Minutes", "Last month", "receipt")
	if found[0].Code != "mail_count" || found[1].Params["id"] != "1" {
		t.Errorf("%+v", found[:2])
	}
}

func TestMailNewsWithNothing(t *testing.T) {
	state := morning()
	state.Staff.Mail = nil
	has(t, staffRun(t, state, "mail_news", nil), "No new email")
}
