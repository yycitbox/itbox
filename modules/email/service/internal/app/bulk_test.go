package app

import (
	"fmt"
	"strings"
	"testing"
)

func ids(list []summary) string {
	out := make([]string, len(list))
	for i, m := range list {
		out[i] = itoa(m.ID)
	}
	return strings.Join(out, ",")
}

func three(t *testing.T) (*fixture, int64) {
	f, ann := connected(t)
	f.mail.mailbox(t, "ann@acme.test")
	for _, s := range []string{"one", "two", "three"} {
		f.mail.deliver(t, "ann@acme.test", "INBOX", letter(s, s))
	}
	f.sync(ann)
	return f, ann
}

func TestSeveralMessagesAtOnce(t *testing.T) {
	f, ann := three(t)
	const url = "/api/portal/email/messages/bulk"
	all := f.in(ann, "INBOX")
	do := func(body string) {
		t.Helper()
		f.ok("ann", "POST", url, body, nil)
		f.sync(ann)
	}

	do(`{"do":"read","ids":[` + ids(all) + `]}`)
	for _, m := range f.in(ann, "INBOX") {
		if !m.Seen {
			t.Fatalf("%s is still unread", m.Subject)
		}
	}
	do(`{"do":"unread","ids":[` + ids(all[:1]) + `]}`)
	if got := f.in(ann, "INBOX"); got[0].Seen || !got[1].Seen {
		t.Fatalf("seen = %v %v", got[0].Seen, got[1].Seen)
	}

	do(`{"do":"delete","ids":[` + ids(all[:2]) + `]}`)
	if got := subjects(f.in(ann, "INBOX")); got != all[2].Subject {
		t.Fatalf("inbox = %q", got)
	}
	trash := f.in(ann, "Trash")
	if len(trash) != 2 {
		t.Fatalf("trash = %q", subjects(trash))
	}

	do(fmt.Sprintf(`{"do":"move","folder":%d,"ids":[%s]}`, f.folder(ann, "INBOX"), ids(trash)))
	if got := f.in(ann, "INBOX"); len(got) != 3 {
		t.Fatalf("inbox after moving back = %q", subjects(got))
	}
}

func TestSeveralAtOnceOnlyReachesYourOwn(t *testing.T) {
	f, ann := three(t)
	all := f.in(ann, "INBOX")
	const url = "/api/portal/email/messages/bulk"
	if code, _ := f.call("ben", "POST", url, `{"do":"delete","ids":[`+ids(all)+`]}`); code != 404 {
		t.Fatalf("ben deleted ann's mail: %d", code)
	}
	// One that is gone stops the whole request, so nothing is half done unseen.
	if code, _ := f.call("ann", "POST", url, `{"do":"delete","ids":[`+ids(all)+`,999999]}`); code != 404 {
		t.Fatalf("unknown message: %d", code)
	}
	if code, _ := f.call("ann", "POST", url, `{"do":"explode","ids":[`+ids(all)+`]}`); code != 400 {
		t.Fatalf("unknown action: %d", code)
	}
	f.sync(ann)
	if got := f.in(ann, "INBOX"); len(got) != 3 {
		t.Fatalf("inbox = %q", subjects(got))
	}
}

func TestEmptyingTrash(t *testing.T) {
	f, ann := three(t)
	f.ok("ann", "POST", "/api/portal/email/messages/bulk", `{"do":"delete","ids":[`+ids(f.in(ann, "INBOX")[:2])+`]}`, nil)
	f.sync(ann)
	url := func(folder string) string {
		return fmt.Sprintf("/api/portal/email/accounts/%d/folders/%d/empty", ann, f.folder(ann, folder))
	}
	if code, _ := f.call("ben", "POST", url("Trash"), `{}`); code != 404 {
		t.Fatalf("ben emptied ann's trash: %d", code)
	}
	if code, _ := f.call("ann", "POST", url("INBOX"), `{}`); code != 400 {
		t.Fatalf("the inbox was emptied: %d", code)
	}
	f.ok("ann", "POST", url("Trash"), `{}`, nil)
	f.sync(ann)
	if got := f.in(ann, "Trash"); len(got) != 0 {
		t.Fatalf("trash = %q", subjects(got))
	}
	if got := f.in(ann, "INBOX"); len(got) != 1 {
		t.Fatalf("inbox = %q", subjects(got))
	}
	// Already empty is not a fault.
	f.ok("ann", "POST", url("Trash"), `{}`, nil)
}
