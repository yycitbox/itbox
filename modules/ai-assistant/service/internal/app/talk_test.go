package app

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const (
	isWork = `{"kind":"work"}`
	isTalk = `{"kind":"talk"}`
	isHelp = `{"kind":"help"}`
)

// Small talk and general help are answered by the model itself: nothing of the
// company's is read, and general help is marked as such.
func TestStaffTalkReadsNothing(t *testing.T) {
	for _, c := range []struct {
		question, kind string
		general        bool
	}{
		{"hello", isTalk, false},
		{"write a polite reminder to Ben", isHelp, true},
	} {
		f, state := staffed(t)
		f.replies = []string{c.kind, "Sure."}
		status, events := f.staffAsk("staff", c.question)
		if status != 200 || kinds(events) != "opinion done" || events[0]["text"] != "Sure." {
			t.Fatalf("%q: %d %s %v", c.question, status, kinds(events), events)
		}
		if got := events[0]["general"] == true; got != c.general {
			t.Errorf("%q: general = %v", c.question, got)
		}
		for _, seen := range state.Seen {
			if strings.Contains(seen, "/wiki/") {
				t.Errorf("%q read %s", c.question, seen)
			}
		}
	}
}

// The reply in conversation knows what was said, and is told what it cannot do.
func TestStaffTalkRemembers(t *testing.T) {
	f, _ := staffed(t)
	f.replies = []string{isHelp, "Dear Ben, please remember.", isHelp, "Shorter."}
	_, events := f.post(t.Context(), staffThinkPath, "staff", `{"question":"write a reminder"}`)
	var sent []string
	f.before = func(_ *http.Request, body string) { sent = append(sent, body) }
	f.staffPost(fmt.Sprintf(`{"question":"make it shorter","chat":%d}`, chatOf(t, events)))
	if len(sent) != 2 || !strings.Contains(sent[1], "Dear Ben, please remember.") || !strings.Contains(sent[1], "Never say you have") {
		t.Errorf("sent %v", sent)
	}
}

// When the model's sorting can't be read, the message is taken as about work.
func TestStaffTalkDefaultsToWork(t *testing.T) {
	f, _ := staffed(t)
	f.replies = []string{"what?", enough, "Two weeks before [1]."}
	_, events := f.staffAsk("staff", "leave?")
	if kinds(events) != "facts opinion done" {
		t.Errorf("%s %v", kinds(events), events)
	}
}
