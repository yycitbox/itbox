package tools

import (
	"strings"
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

// office is Sara's desk with every staff page in use.
func busy() *fakeplatform.State {
	d := desk()
	s := &d.Staff
	for _, f := range []string{"chat", "email", "meeting-transcripts", "voip"} {
		s.Running[f] = true
	}
	s.Groups = []string{"hr"}
	s.Files = []string{"sara.k/contract.pdf", "sara.k/photos/dog.png", "hr/leave form.docx", "shared/price list.xlsx"}
	s.Trash = []string{"old notes.txt"}
	s.Unread = map[string]int{"dm:ben": 2, "group:hr": 1, "custom:3": 4}
	s.ChatGroups = map[string]string{"3": "Project X"}
	s.Messages = []fakeplatform.Message{{From: "ben", Content: "The sales numbers are ready", At: "2026-12-30T10:00:00Z"}}
	s.MailAccount = true
	s.Mail = []fakeplatform.Letter{{From: "Northwind", Subject: "Invoice 12", Date: "2026-12-29T09:00:00Z", Snippet: "Please pay by Friday"}}
	s.Meetings = []fakeplatform.Meeting{{StartedAt: "2026-12-28T15:00:00Z", Speakers: []string{"ben", "sara.k"}}}
	s.Extension, s.Phones = "101", map[string]string{"Ben Ortiz": "102"}
	return d
}

func args(pairs ...string) map[string]string {
	m := map[string]string{}
	for i := 0; i+1 < len(pairs); i += 2 {
		m[pairs[i]] = pairs[i+1]
	}
	return m
}

func TestStaffFilesAreListed(t *testing.T) {
	has(t, staffRun(t, busy(), "files", nil), "contract.pdf", "photos/", "leave form.docx", "price list.xlsx")
	has(t, staffRun(t, busy(), "files", args("show", "trash")), "old notes.txt")
	has(t, staffRun(t, busy(), "files", args("show", "recent")), "sara.k/contract.pdf")
}

// One letter wrong still finds it, said as a guess.
func TestStaffFilesSayWhatIsClose(t *testing.T) {
	got := staffRun(t, busy(), "files", args("name", "contact pdf"))
	has(t, got, "No file", "close name", "sara.k/contract.pdf")
	none := staffRun(t, busy(), "files", args("name", "zebra"))
	has(t, none, "No file", "contract.pdf")
	hasNot(t, none, "close name")
}

func TestStaffListsWikiContactsAndTasks(t *testing.T) {
	has(t, staffRun(t, busy(), "wiki_pages", nil), "Leave")
	has(t, staffRun(t, busy(), "contacts", nil), "Ali Acme")
	has(t, staffRun(t, busy(), "contacts", args("name", "Alli")), "No contact", "Close names", "Ali Acme")
	all := staffRun(t, busy(), "tasks", args("who", "all"))
	has(t, all, "Office", "Order paper", "Fix the door", "ben")
	bens := staffRun(t, busy(), "tasks", args("who", "Ben"))
	has(t, bens, "Fix the door")
	hasNot(t, bens, "Order paper")
}

func TestStaffCalendarLooksBack(t *testing.T) {
	has(t, staffRun(t, busy(), "calendar", args("past", "yes")), "Staff meeting")
}

func TestStaffReadsChatMailMeetingsAndPhone(t *testing.T) {
	has(t, staffRun(t, busy(), "chat", nil), "ben", "2", "hr", "Project X", "4")
	has(t, staffRun(t, busy(), "chat", args("words", "sales")), "The sales numbers are ready", "ben")
	has(t, staffRun(t, busy(), "email", nil), "Northwind", "Invoice 12", "Please pay by Friday")
	has(t, staffRun(t, busy(), "email", args("words", "invoice")), "Invoice 12")
	has(t, staffRun(t, busy(), "meetings", nil), "ben, sara.k")
	phone := staffRun(t, busy(), "phone", nil)
	has(t, phone, "101", "Ben Ortiz", "102")
	// The phone's password is on the same page and is never read out.
	hasNot(t, phone, "sip-secret")
	has(t, staffRun(t, busy(), "my_features", nil), "sara.k", "hr", "Phone is working")

	empty := busy()
	empty.Staff.MailAccount, empty.Staff.Unread, empty.Staff.Meetings, empty.Staff.Extension = false, nil, nil, ""
	has(t, staffRun(t, empty, "email", nil), "not connected")
	has(t, staffRun(t, empty, "chat", nil), "No unread")
	has(t, staffRun(t, empty, "meetings", nil), "No meeting")
	has(t, staffRun(t, empty, "phone", nil), "no extension")
}

// A long list is cut with its size said, never dropped whole.
func TestStaffLongListsStay(t *testing.T) {
	many := busy()
	for range 200 {
		many.Staff.Files = append(many.Staff.Files, "sara.k/"+strings.Repeat("x", 30)+string(rune('a'+len(many.Staff.Files)%26))+strings.Repeat("y", len(many.Staff.Files)%40)+".txt")
	}
	got := staffRun(t, many, "files", nil)
	has(t, got, "contract.pdf", "more", "price list.xlsx")
}

// A feature that isn't installed or running is said to be off, not broken.
func TestStaffPagesThatAreNotRunning(t *testing.T) {
	off := busy()
	for _, f := range []string{"chat", "email", "meeting-transcripts", "voip"} {
		off.Staff.Running[f] = false
	}
	for name, feature := range map[string]string{"chat": "Chat", "email": "Email", "meetings": "Meeting Transcripts", "phone": "Phone"} {
		has(t, staffRun(t, off, name, nil), feature+" is not available")
	}
}

func TestStaffCalendarSaysWhenThePastWasEmpty(t *testing.T) {
	empty := busy()
	empty.Staff.Events = nil
	has(t, staffRun(t, empty, "calendar", args("past", "yes", "days", "7")), "last 7 days")
}

// Words that say when are not words an event is named by.
func TestStaffCalendarIgnoresWhenWords(t *testing.T) {
	for _, words := range []string{"tomorrow", "today", "this week", "فردا"} {
		has(t, staffRun(t, busy(), "calendar", args("words", words)), "Staff meeting")
	}
}
