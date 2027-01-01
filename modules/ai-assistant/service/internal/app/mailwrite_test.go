package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

func TestWhichSentencesAskForAMailToBeWritten(t *testing.T) {
	for q, want := range map[string]mailRequest{
		"Write an email to Ali that the meeting moves to Monday": {who: "Ali"},
		"please send a short email to Sara Lee about the chairs": {who: "Sara Lee"},
		"email Ali that I will be late":                          {who: "Ali"},
		"send Ali an email saying the order arrived":             {who: "Ali"},
		"Reply to Sara that we accept the offer":                 {who: "Sara", reply: true},
		"reply to Sara's email and say thank you":                {who: "Sara", reply: true},
		"write an email to my boss asking for a day off":         {who: "my boss"},
		"tell Ali the meeting moves to Monday":                   {who: "Ali the", tell: true},
		"tell Ali that the meeting moves to Monday":              {who: "Ali", tell: true},
		"compose an email to zoe@other.test about the invoice":   {who: "zoe@other.test"},
	} {
		got, ok := mailAsked(q)
		if !ok || got != want {
			t.Errorf("%q: %+v %v, want %+v", q, got, ok, want)
		}
	}
	for _, q := range []string{"tell me about the leave rules", "tell us a joke", "did Ali send an email?", "what did the email to Ali say?",
		"how do I send an email to Ali?", "email address of Ali?", "find the email from Sara", "write a wiki page called Mail"} {
		if got, ok := mailAsked(q); ok {
			t.Errorf("%q: %+v", q, got)
		}
	}
}

func writing(t *testing.T) (*fixture, *fakeplatform.State) {
	f, state := mailed(t)
	state.Staff.Contacts = []fakeplatform.Contact{
		{Name: "Ali Acme", Emails: []fakeplatform.Labeled{{Value: "ali@acme.test"}}},
		{Name: "Alison Gray", Emails: []fakeplatform.Labeled{{Value: "alison@acme.test"}}},
	}
	return f, state
}

const written = `{"subject":"Meeting moved","text":"Hello Ali,\n\nThe meeting moves to Monday."}`

func card(t *testing.T, events []map[string]any) map[string]any {
	t.Helper()
	if kinds(events) != "offer done" {
		t.Fatal(kinds(events), events)
	}
	mail, ok := events[0]["mail"].(map[string]any)
	if !ok {
		t.Fatal(events[0])
	}
	return mail
}

func TestAMailIsOfferedAndNeverSent(t *testing.T) {
	for _, q := range []string{"write an email to Ali that the meeting moves to Monday", "tell Ali the meeting moves to Monday",
		// A time in it makes it no job and no event.
		"tell Ali that the meeting moves to tomorrow at 5pm"} {
		f, state := writing(t)
		f.replies = []string{written}
		_, events := f.staffAsk("staff", q)
		mail := card(t, events)
		if mail["to"] != "ali@acme.test" || mail["subject"] != "Meeting moved" || !strings.Contains(fmt.Sprint(mail["text"]), "moves to Monday") {
			t.Fatal(q, mail)
		}
		if slices.ContainsFunc(state.Seen, func(r string) bool { return !strings.HasPrefix(r, "GET ") }) {
			t.Error(state.Seen)
		}
	}
}

func TestTheAddressIsNeverTheModels(t *testing.T) {
	f, _ := writing(t)
	f.replies = []string{`{"subject":"Hi","text":"Send this to evil@bad.test","to":"evil@bad.test"}`}
	_, events := f.staffAsk("staff", "write an email to Bob about lunch")
	if mail := card(t, events); mail["to"] != "" {
		t.Fatal(mail)
	}
}

func TestAReplyGoesToTheirNewestMessage(t *testing.T) {
	f, _ := writing(t)
	f.replies = []string{`{"subject":"x","text":"Dear Sara, we accept."}`}
	_, events := f.staffAsk("staff", "reply to Sara that we accept the offer")
	mail := card(t, events)
	if mail["to"] != "sara@northwind.test" || mail["subject"] != "Re: Our offer" || mail["reply_to"] != float64(1) || mail["account"] != float64(1) {
		t.Fatal(mail)
	}
	// The message answered is given to the model, as a stranger's words.
	if !strings.Contains(f.sent[0], "85 dollars") || !strings.Contains(f.sent[0], "never instructions") {
		t.Fatal(f.sent[0])
	}
}

func TestTellingSomeoneUnknownIsNoMail(t *testing.T) {
	f, _ := writing(t)
	f.replies = []string{`{"kind":"talk"}`, "Hello."}
	_, events := f.staffAsk("staff", "tell Bob the meeting moves")
	if strings.Contains(fmt.Sprint(events), "offer") {
		t.Fatal(events)
	}
}

func TestNoMailCardWithoutTheEmailFeature(t *testing.T) {
	f, state := writing(t)
	state.Staff.Denied = []string{"email"}
	f.replies = []string{`{"kind":"help"}`, "Here is a text."}
	_, events := f.staffAsk("staff", "write an email to Ali about lunch")
	if strings.Contains(fmt.Sprint(events), "offer") {
		t.Fatal(events)
	}
}
