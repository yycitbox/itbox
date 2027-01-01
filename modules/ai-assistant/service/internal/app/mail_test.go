package app

import (
	"fmt"
	"strings"
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

// mailed is a member of staff with some mail.
func mailed(t *testing.T) (*fixture, *fakeplatform.State) {
	f, state := staffed(t)
	f.a.Mail = f.a.Platform
	state.Staff.Running["email"] = true
	state.Staff.MailAccount = true
	state.Staff.Mail = []fakeplatform.Letter{
		{From: "Sara Lee", Addr: "sara@northwind.test", Subject: "Our offer", Date: "2026-12-29T09:00:00Z", Snippet: "Hello, as we discussed",
			Text: "Hello, as we discussed.\n\nWe can deliver the chairs for 85 dollars each.\n\nLet us meet on Tuesday at 3pm to sign."},
		{From: "Newsletter", Addr: "news@shop.test", Subject: "Weekly deals", Date: "2026-12-28T09:00:00Z", Seen: true, Text: "Everything for the office."},
	}
	return f, state
}

func TestAQuestionAboutMailReadsTheMailFirst(t *testing.T) {
	f, _ := mailed(t)
	f.replies = []string{`{"next":"answer","args":{},"text":""}`, "85 dollars each [1]."}
	_, events := f.staffAsk("staff", "what price did Sara offer in her email?")
	if kinds(events) != "facts opinion done" {
		t.Fatal(kinds(events), events)
	}
	if said := fmt.Sprint(events[0]); !strings.Contains(said, "mail_match") || !strings.Contains(said, "85 dollars") {
		t.Fatal(said)
	}
	// It was not taken for small talk, and the model had the message.
	if !strings.Contains(f.sent[0], "85 dollars") {
		t.Fatal(f.sent[0])
	}
}

func TestWhatIsNewInMyMailReadsTheNews(t *testing.T) {
	for _, q := range []string{"what's new in my mail?", "summarize my new emails", "which emails are waiting for my answer?", "tell me what is new in my email"} {
		f, _ := mailed(t)
		f.replies = []string{`{"next":"answer","args":{},"text":""}`, "Sara made an offer [1]."}
		_, events := f.staffAsk("staff", q)
		if len(events) == 0 || events[0]["tool"] != "mail_news" {
			t.Errorf("%q: %v", q, events)
		}
	}
}

// "What did Sara offer" does not say email, and that is where it is.
func TestAQuestionAboutWhatSomeoneSaidReadsTheirMailToo(t *testing.T) {
	for _, q := range []string{"What price did Sara offer for the chairs?", "what did Sara Lee say about the chairs?"} {
		f, _ := mailed(t)
		f.replies = []string{`{"next":"answer","args":{},"text":""}`, "85 dollars [1]."}
		_, events := f.staffAsk("staff", q)
		if len(events) == 0 || events[0]["tool"] != "mail_search" || !strings.Contains(fmt.Sprint(events[0]), "85 dollars") {
			t.Errorf("%q: %v", q, events)
		}
	}
	// Nothing of theirs says it: no word about mail.
	f, _ := mailed(t)
	f.replies = []string{`{"next":"answer","args":{},"text":""}`, "I don't know."}
	_, events := f.staffAsk("staff", "what did Bob promise about parking?")
	if strings.Contains(fmt.Sprint(events), "mail") {
		t.Error(events)
	}
}

// The news is read whole beforehand: the model is asked once, for the answer.
func TestTheNewsIsAnsweredWithoutLookingAgain(t *testing.T) {
	f, _ := mailed(t)
	f.replies = []string{"Sara made an offer [1]."}
	_, events := f.staffAsk("staff", "what's new in my mail?")
	if kinds(events) != "facts opinion done" || len(f.sent) != 1 {
		t.Fatal(kinds(events), len(f.sent), events)
	}
}

// "write" and "make" are not always a request to write something.
func TestAskingWhatWasWrittenReadsTheMail(t *testing.T) {
	for _, q := range []string{"what did Sara write in her email?", "did Sara make an offer in her email?"} {
		if mailRead(q) != "mail_search" {
			t.Error(q, mailRead(q))
		}
	}
	if !alsoMail("what did Sara write about the chairs?") {
		t.Error("what someone wrote")
	}
}

func TestMailIsNotReadForOtherQuestions(t *testing.T) {
	for _, q := range []string{"how do I connect my email?", "help me write an email asking for a day off", "ask your manager about leave"} {
		if mailRead(q) != "" {
			t.Error(q, mailRead(q))
		}
	}
}
