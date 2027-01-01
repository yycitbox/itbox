package app

import (
	"testing"
	"time"
)

// The side menu's dot asks when the newest unread inbox message was sent.
func TestNewestUnreadInboxMessage(t *testing.T) {
	f, ann := connected(t)
	type answer struct{ Newest *time.Time }
	ask := func(who string) *time.Time {
		t.Helper()
		var out answer
		f.ok(who, "GET", "/api/portal/email/unread", "", &out)
		return out.Newest
	}
	f.sync(ann)
	if got := ask("ann"); got != nil {
		t.Fatalf("empty mailbox: %v", got)
	}
	f.mail.deliver(t, "ann@acme.test", "INBOX", letter("hello", "hi"))
	f.sync(ann)
	if ask("ann") == nil {
		t.Fatal("new mail was not seen")
	}
	if got := ask("ben"); got != nil {
		t.Fatalf("ben was told of ann's mail: %v", got)
	}
	f.ok("ann", "PATCH", "/api/portal/email/messages/"+itoa(f.in(ann, "INBOX")[0].ID), `{"seen":true}`, nil)
	if got := ask("ann"); got != nil {
		t.Fatalf("read mail still counts: %v", got)
	}
}
