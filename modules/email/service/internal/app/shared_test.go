package app

import (
	"fmt"
	"strings"
	"testing"
)

// shared sets up info@acme.test for ann alone, with one message in it.
func shared(t *testing.T) (*fixture, int64) {
	f, _ := connected(t)
	f.mail.mailbox(t, "info@acme.test")
	f.mail.deliver(t, "info@acme.test", "INBOX", letter("price", "how much?"))
	var out struct{ ID int64 }
	f.ok("boss", "POST", "/api/email/shared", `{"address":"Info@acme.test","password":"pw-info@acme.test","name":"Acme","members":["Ann"]}`, &out)
	f.sync(out.ID)
	return f, out.ID
}

type setupOut struct{ Accounts []account }

func (f *fixture) accountsOf(who string) []string {
	f.t.Helper()
	var out setupOut
	f.ok(who, "GET", "/api/portal/email/setup", "", &out)
	var got []string
	for _, a := range out.Accounts {
		got = append(got, fmt.Sprintf("%s %v", a.Address, a.Shared))
	}
	return got
}

func TestASharedMailboxIsReadByItsMembersAndNobodyElse(t *testing.T) {
	f, info := shared(t)
	if got := strings.Join(f.accountsOf("ann"), ","); got != "ann@acme.test false,info@acme.test true" {
		t.Fatalf("ann has %s", got)
	}
	if got := f.accountsOf("ben"); len(got) != 0 {
		t.Fatalf("ben has %v", got)
	}
	m := f.in(info, "INBOX")[0]
	inbox, trash := f.folder(info, "INBOX"), f.folder(info, "Trash")
	const base = "/api/portal/email"
	msg := base + "/messages/" + itoa(m.ID)
	box := base + "/accounts/" + itoa(info)
	for _, c := range [][3]string{
		{"GET", box + "/folders", ""},
		{"POST", box + "/sync", "{}"},
		{"PUT", box + "/signature", `{"signature":"x"}`},
		{"POST", box + "/folders/" + itoa(trash) + "/empty", "{}"},
		{"GET", base + "/messages?folder=" + itoa(inbox), ""},
		{"GET", msg, ""},
		{"GET", msg + "/files/0", ""},
		{"PATCH", msg, `{"seen":true}`},
		{"POST", msg + "/move", `{"folder":` + itoa(trash) + `}`},
		{"DELETE", msg, ""},
		{"POST", base + "/messages/bulk", `{"do":"delete","ids":[` + itoa(m.ID) + `]}`},
		{"POST", base + "/send", `{"account":` + itoa(info) + `,"to":"x@x.test","subject":"s","text":"t"}`},
	} {
		code, out := f.call("ben", c[0], c[1], c[2])
		// A list is empty rather than missing.
		if code != 404 && !(code == 200 && strings.Contains(string(out), `"messages":[]`)) {
			t.Errorf("ben %s %s: %d %s", c[0], c[1], code, out)
		}
	}
	var found listed
	f.ok("ben", "GET", base+"/messages?q=price", "", &found)
	if len(found.Messages) != 0 {
		t.Errorf("ben found %s", subjects(found.Messages))
	}
	f.ok("ann", "GET", msg, "", nil)
	f.ok("ann", "PATCH", msg, `{"seen":true}`, nil)
}

func TestMembersCannotTakeASharedMailboxOver(t *testing.T) {
	f, info := shared(t)
	box := "/api/portal/email/accounts/" + itoa(info)
	if code, _ := f.call("ann", "DELETE", box, ""); code != 403 {
		t.Fatalf("a member disconnected it: %d", code)
	}
	if code, _ := f.call("ann", "PUT", box, `{"name":"Mine","password":""}`); code != 403 {
		t.Fatalf("a member changed it: %d", code)
	}
	if code, _ := f.call("ann", "POST", "/api/email/shared", `{}`); code != 401 {
		t.Fatalf("an employee used the admin's route: %d", code)
	}
}

func TestAnAnswerFromASharedMailboxSaysWhoWrote(t *testing.T) {
	f, info := shared(t)
	m := f.in(info, "INBOX")[0]
	f.ok("ann", "POST", "/api/portal/email/send", `{"account":`+itoa(info)+`,"reply_to":`+itoa(m.ID)+`,"to":"zoe@other.test","subject":"Re: price","text":"85"}`, nil)
	f.sync(info)
	if got := f.in(info, "INBOX")[0].AnsweredBy; got != "ann" {
		t.Fatalf("answered by %q", got)
	}
}

func TestTheAdminChangesWhoIsIn(t *testing.T) {
	f, info := shared(t)
	url := "/api/email/shared/" + itoa(info)
	if code, _ := f.call("boss", "PUT", url, `{"name":"Acme","members":["nobody"]}`); code != 400 {
		t.Fatalf("a stranger was added: %d", code)
	}
	f.ok("boss", "PUT", url, `{"name":"Acme","members":["ben"]}`, nil)
	if got := f.accountsOf("ben"); len(got) != 1 {
		t.Fatalf("ben has %v", got)
	}
	if got := f.accountsOf("ann"); len(got) != 1 {
		t.Fatalf("ann still has %v", got)
	}
	var page struct{ Accounts []account }
	f.ok("boss", "GET", "/api/email/settings", "", &page)
	for _, a := range page.Accounts {
		if a.ID == info && (!a.Shared || strings.Join(a.Members, ",") != "ben") {
			t.Fatalf("admin sees %+v", a)
		}
	}
	// A personal mailbox can't be opened to others this way.
	var own int64
	if err := f.db.QueryRow(t.Context(), `SELECT id FROM mail_accounts WHERE username = 'ann'`).Scan(&own); err != nil {
		t.Fatal(err)
	}
	if code, _ := f.call("boss", "PUT", "/api/email/shared/"+itoa(own), `{"name":"x","members":["ben"]}`); code != 404 {
		t.Fatalf("ann's own mailbox was shared: %d", code)
	}
}
