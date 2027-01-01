package app

import (
	"slices"
	"strings"
	"testing"
)

func thread(f *fixture, id int64) []string {
	f.t.Helper()
	var out struct{ Thread []summary }
	f.ok("ann", "GET", "/api/portal/email/messages/"+itoa(id), "", &out)
	var got []string
	for _, m := range out.Thread {
		got = append(got, m.Subject)
	}
	return got
}

func answering(subject, to, header string) string {
	return strings.Replace(letter(subject, "text"), "Subject:", header+": "+to+"\r\nSubject:", 1)
}

func TestAnOpenedMessageListsItsConversation(t *testing.T) {
	f, ann := connected(t)
	f.mail.mailbox(t, "ann@acme.test")
	// letter's Message-ID is the subject with dashes, at other.test.
	f.mail.deliver(t, "ann@acme.test", "INBOX", letter("offer", "text"))
	f.mail.deliver(t, "ann@acme.test", "Sent", answering("answer", "<offer@other.test>", "References"))
	f.mail.deliver(t, "ann@acme.test", "INBOX", answering("thanks", "<offer@other.test> <answer@other.test>", "References"))
	// Some programs name only the message answered.
	f.mail.deliver(t, "ann@acme.test", "INBOX", answering("short", "<offer@other.test>", "In-Reply-To"))
	f.mail.deliver(t, "ann@acme.test", "Trash", answering("binned", "<offer@other.test>", "References"))
	f.mail.deliver(t, "ann@acme.test", "INBOX", letter("unrelated", "text"))
	f.sync(ann)

	find := func(folder, subject string) int64 {
		t.Helper()
		for _, m := range f.in(ann, folder) {
			if m.Subject == subject {
				return m.ID
			}
		}
		t.Fatalf("no %s", subject)
		return 0
	}
	same := func(id int64, want ...string) {
		t.Helper()
		got := thread(f, id)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("conversation = %v, want %v", got, want)
		}
	}
	same(find("INBOX", "offer"), "answer", "thanks", "short")
	same(find("INBOX", "thanks"), "offer", "answer", "short")
	same(find("Sent", "answer"), "offer", "thanks", "short")
	same(find("INBOX", "unrelated"))
}
