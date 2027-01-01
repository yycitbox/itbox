package app

import (
	"fmt"
	"testing"
)

const meeting = `{"title":"Sign with Sara","when":"on Tuesday at 3pm"}`

// The mail is of Tuesday 29 December 2026: "Tuesday" is the one after it.
func TestAMeetingInAMailBecomesAFilledCard(t *testing.T) {
	f, _ := mailed(t)
	f.replies = []string{meeting}
	status, out := f.do("POST", "/api/portal/ai/email-plan", "staff", `{"id":1,"kind":"event"}`)
	if status != 200 {
		t.Fatal(status, out)
	}
	p := out["plan"].(map[string]any)
	if p["kind"] != "event" || p["title"] != "Sign with Sara" || p["date"] != "2027-01-05" || p["start"] != "15:00" {
		t.Fatal(p)
	}
}

// Words the mail does not hold are not a date: the mail's own are read instead.
func TestTheDateOfAMailIsNeverTheModels(t *testing.T) {
	f, _ := mailed(t)
	f.replies = []string{`{"title":"Sign","when":"1 March at 9am"}`}
	_, out := f.do("POST", "/api/portal/ai/email-plan", "staff", `{"id":1,"kind":"event"}`)
	if p := out["plan"].(map[string]any); p["date"] != "2027-01-05" || p["start"] != "15:00" {
		t.Fatal(p)
	}
}

func TestAMailPlanNeedsTheRightPerson(t *testing.T) {
	f, state := mailed(t)
	for who, want := range map[string]int{"": 401} {
		if status, _ := f.do("POST", "/api/portal/ai/email-plan", who, `{"id":1,"kind":"event"}`); status != want {
			t.Error(who, status)
		}
	}
	if status, _ := f.do("POST", "/api/portal/ai/email-plan", "staff", `{"id":99,"kind":"event"}`); status != 404 {
		t.Error("a message that is not theirs", status)
	}
	state.Staff.Denied = []string{"email"}
	if status, _ := f.do("POST", "/api/portal/ai/email-plan", "staff", `{"id":1,"kind":"event"}`); status != 403 {
		t.Error("without email", status)
	}
	if len(f.sent) != 0 {
		t.Fatal(f.sent)
	}
}

func TestAskingInChatForTheMeetingInAMail(t *testing.T) {
	for _, q := range []string{"add the meeting in Sara's email to my calendar", "put the meeting from the email from Sara Lee in my calendar"} {
		f, _ := mailed(t)
		f.replies = []string{meeting}
		_, events := f.staffAsk("staff", q)
		if kinds(events) != "offer done" {
			t.Fatal(q, kinds(events), events)
		}
		if p := fmt.Sprint(events[0]["plan"]); events[0]["plan"].(map[string]any)["date"] != "2027-01-05" {
			t.Fatal(p)
		}
	}
}

func TestOrdinaryPlansAreNotTakenFromMail(t *testing.T) {
	for _, q := range []string{"add a meeting with Sara tomorrow at 3pm", "remind me to email Sara on Friday", "did I add the meeting from Sara's email?"} {
		if who, kind := mailPlanAsked(q); who != "" {
			t.Error(q, who, kind)
		}
	}
}
