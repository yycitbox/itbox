package app

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
)

// mailboxWith gives ann a mailbox that takes several rounds to copy.
func mailboxWith(t *testing.T, count map[string]int) (*fixture, int64) {
	f, acc := connected(t)
	f.a.First, f.a.Chunk = 2, 2
	for folder, n := range count {
		for i := range n {
			f.mail.deliver(t, "ann@acme.test", folder, letter(fmt.Sprintf("%s %d", folder, i), "x"))
		}
	}
	return f, acc
}

// copied is the folder of each stored message, in the order they were copied.
func (f *fixture) copied() []string {
	f.t.Helper()
	rows, err := f.db.Query(f.t.Context(), `SELECT d.name FROM mail_messages m JOIN mail_folders d ON d.id = m.folder_id ORDER BY m.id`)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, name)
	}
	return out
}

func TestNewestOfTheMainFoldersComesFirstAndTheArchiveLast(t *testing.T) {
	f, acc := mailboxWith(t, map[string]int{"INBOX": 5, "Sent": 3, "Archive": 3, "Trash": 1})
	f.sync(acc)
	want := "[INBOX INBOX Sent Sent INBOX INBOX INBOX Sent Trash Archive Archive Archive]"
	if got := fmt.Sprint(f.copied()); got != want {
		t.Fatalf("order:\n got %s\nwant %s", got, want)
	}
}

func TestMailArrivingDuringALongCopyIsCopiedAtOnce(t *testing.T) {
	f, acc := mailboxWith(t, map[string]int{"INBOX": 2, "Archive": 8})
	var once sync.Once
	f.mail.onFetch = func() error {
		var n int
		if err := f.db.QueryRow(t.Context(), `SELECT count(*) FROM mail_messages`).Scan(&n); err == nil && n >= 4 {
			once.Do(func() { f.mail.deliver(t, "ann@acme.test", "INBOX", letter("While copying", "hello")) })
		}
		return nil
	}
	f.sync(acc)
	var before int
	if err := f.db.QueryRow(t.Context(), `SELECT count(*) FROM mail_messages WHERE id > (SELECT id FROM mail_messages WHERE subject = 'While copying')`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if got := f.copied(); len(got) != 11 || before < 2 {
		t.Fatalf("%d copied, %d after the new one: %v", len(got), before, got)
	}
}

type setupCopy struct {
	Accounts []struct {
		Copy *struct {
			Done, Total int
			LeftSeconds int `json:"left_seconds"`
			Paused      bool
		}
	}
}

func TestACopyShowsHowFarItIs(t *testing.T) {
	f, acc := mailboxWith(t, map[string]int{"INBOX": 4, "Archive": 4})
	var mu sync.Mutex
	var seen []string
	f.mail.onFetch = func() error {
		var out setupCopy
		f.ok("ann", "GET", "/api/portal/email/setup", "", &out)
		if c := out.Accounts[0].Copy; c != nil {
			mu.Lock()
			defer mu.Unlock()
			seen = append(seen, fmt.Sprintf("%d/%d", c.Done, c.Total))
		}
		return nil
	}
	f.sync(acc)
	f.mail.onFetch = nil
	if len(seen) == 0 || seen[0] != "0/8" || seen[len(seen)-1] == "0/8" {
		t.Fatalf("progress: %v", seen)
	}
	var out setupCopy
	f.ok("ann", "GET", "/api/portal/email/setup", "", &out)
	if out.Accounts[0].Copy != nil {
		t.Fatalf("still shown when done: %+v", out.Accounts[0].Copy)
	}
	// A few new mails are not worth a progress bar.
	f.mail.deliver(t, "ann@acme.test", "INBOX", letter("One more", "x"))
	shown := 0
	f.mail.onFetch = func() error {
		var out setupCopy
		f.ok("ann", "GET", "/api/portal/email/setup", "", &out)
		if out.Accounts[0].Copy != nil {
			shown++
		}
		return nil
	}
	f.sync(acc)
	if shown != 0 {
		t.Fatal("a bar for one new mail")
	}
}

func TestAStoppedCopyShowsAsPausedAndCarriesOnFromThere(t *testing.T) {
	f, acc := mailboxWith(t, map[string]int{"INBOX": 8})
	f.mail.onFetch = func() error {
		var n int
		if err := f.db.QueryRow(t.Context(), `SELECT count(*) FROM mail_messages`).Scan(&n); err == nil && n >= 4 {
			return errors.New("the connection is gone")
		}
		return nil
	}
	if err := f.a.Sync(t.Context(), acc); err == nil {
		t.Fatal("the copy should have failed")
	}
	var out setupCopy
	f.ok("ann", "GET", "/api/portal/email/setup", "", &out)
	c := out.Accounts[0].Copy
	if c == nil || !c.Paused || c.Done != 4 || c.Total != 8 {
		t.Fatalf("%+v", c)
	}
	first := ""
	var once sync.Once
	f.mail.onFetch = func() error {
		var out setupCopy
		f.ok("ann", "GET", "/api/portal/email/setup", "", &out)
		if c := out.Accounts[0].Copy; c != nil && !c.Paused {
			once.Do(func() { first = fmt.Sprintf("%d/%d", c.Done, c.Total) })
		}
		return nil
	}
	f.sync(acc)
	// The count goes on from where it was, not from zero.
	if first != "4/8" {
		t.Fatalf("carried on at %q", first)
	}
}

func TestTimeLeft(t *testing.T) {
	if got := secondsLeft(30*time.Second, 100, 900); got != 0 {
		t.Fatalf("too early to say: %d", got)
	}
	if got := secondsLeft(2*time.Minute, 600, 1200); got != 240 {
		t.Fatalf("got %d", got)
	}
}

func TestGmailsCopiesOfTheSameMailAreSkipped(t *testing.T) {
	for attr, want := range map[imap.MailboxAttr]bool{
		imap.MailboxAttrImportant: true, imap.MailboxAttrFlagged: true,
		imap.MailboxAttrAll: false, imap.MailboxAttrSent: false, imap.MailboxAttrNoSelect: true,
	} {
		if got := skipped([]imap.MailboxAttr{attr}); got != want {
			t.Errorf("%s: skipped=%v", attr, got)
		}
	}
}
