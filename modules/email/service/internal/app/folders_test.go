package app

import (
	"fmt"
	"testing"
)

func TestMakingAndRenamingFolders(t *testing.T) {
	f, ann := connected(t)
	f.mail.mailbox(t, "ann@acme.test")
	f.sync(ann)
	base := "/api/portal/email/accounts/" + itoa(ann) + "/folders"
	var made struct{ ID int64 }
	f.ok("ann", "POST", base, `{"name":" Clients "}`, &made)
	if made.ID != f.folder(ann, "Clients") {
		t.Fatalf("id %d", made.ID)
	}
	f.sync(ann)
	f.mail.deliver(t, "ann@acme.test", "Clients", letter("kept", "text"))
	f.sync(ann)

	f.ok("ann", "PUT", fmt.Sprintf("%s/%d", base, made.ID), `{"name":"Customers"}`, nil)
	if f.folder(ann, "Customers") != made.ID {
		t.Fatal("renaming made another folder")
	}
	f.sync(ann)
	if got := subjects(f.in(ann, "Customers")); got != "kept" {
		t.Fatalf("after renaming: %q", got)
	}

	for _, c := range []struct {
		what, method, path, body string
		who                      string
		want                     int
	}{
		{"a name already there", "POST", base, `{"name":"Customers"}`, "ann", 409},
		{"no name", "POST", base, `{"name":"  "}`, "ann", 400},
		{"a wildcard", "POST", base, `{"name":"a*"}`, "ann", 400},
		{"a line break", "POST", base, `{"name":"a\nb"}`, "ann", 400},
		{"the inbox renamed", "PUT", fmt.Sprintf("%s/%d", base, f.folder(ann, "INBOX")), `{"name":"x"}`, "ann", 400},
		{"someone else making", "POST", base, `{"name":"x"}`, "ben", 404},
		{"someone else renaming", "PUT", fmt.Sprintf("%s/%d", base, made.ID), `{"name":"x"}`, "ben", 404},
	} {
		if code, out := f.call(c.who, c.method, c.path, c.body); code != c.want {
			t.Errorf("%s: %d %s", c.what, code, out)
		}
	}
}

func TestDeletingAFolder(t *testing.T) {
	f, ann := connected(t)
	u := f.mail.mailbox(t, "ann@acme.test")
	for _, name := range []string{"Work", "Work/Old"} {
		if err := u.Create(name, nil); err != nil {
			t.Fatal(err)
		}
	}
	f.sync(ann)
	base := "/api/portal/email/accounts/" + itoa(ann) + "/folders"
	url := func(name string) string { return fmt.Sprintf("%s/%d", base, f.folder(ann, name)) }
	// A message the copy here has not seen yet still counts.
	f.mail.deliver(t, "ann@acme.test", "Work/Old", letter("kept", "text"))

	for _, c := range []struct {
		what, who, url string
		want           int
	}{
		{"a folder with a folder inside", "ann", url("Work"), 409},
		{"a folder with mail", "ann", url("Work/Old"), 409},
		{"the inbox", "ann", url("INBOX"), 400},
		{"Trash", "ann", url("Trash"), 400},
		{"someone else's", "ben", url("Work"), 404},
	} {
		if code, out := f.call(c.who, "DELETE", c.url, ""); code != c.want {
			t.Errorf("%s: %d %s", c.what, code, out)
		}
	}
	f.sync(ann)
	if got := subjects(f.in(ann, "Work/Old")); got != "kept" {
		t.Fatalf("after refusals: %q", got)
	}

	var made struct{ ID int64 }
	f.ok("ann", "POST", base, `{"name":"Empty"}`, &made)
	f.ok("ann", "DELETE", fmt.Sprintf("%s/%d", base, made.ID), "", nil)
	f.sync(ann) // gone at the server too, so it does not come back
	var n int
	if err := f.db.QueryRow(t.Context(), `SELECT count(*) FROM mail_folders WHERE account_id = $1 AND name = 'Empty'`, ann).Scan(&n); err != nil || n != 0 {
		t.Fatalf("still there: %d %v", n, err)
	}
}
