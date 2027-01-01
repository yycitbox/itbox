package fakeplatform

import (
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// StaffSession is the only employee cookie the fake accepts.
const StaffSession = "staff"

// Staff is what one person's own pages show them. The real platform does the
// narrowing; the fake holds only theirs.
type Staff struct {
	Username string          `json:"username"`
	Denied   []string        `json:"denied"`  // module ids their groups don't have
	Running  map[string]bool `json:"running"` // feature id -> running
	Pages    []Page          `json:"pages"`
	Files    []string        `json:"files"`
	// Content is what is in a file, by its path.
	Content  map[string]string `json:"content"`
	Events   []Appointment     `json:"events"`
	Contacts []Contact         `json:"contacts"`
	Boards   []Board           `json:"boards"`

	Groups      []string          `json:"groups"`
	Trash       []string          `json:"trash"`
	Unread      map[string]int    `json:"unread"` // thread key -> count
	ChatGroups  map[string]string `json:"chat_groups"`
	Messages    []Message         `json:"messages"`
	Mail        []Letter          `json:"mail"` // empty with no account
	MailAccount bool              `json:"mail_account"`
	Meetings    []Meeting         `json:"meetings"`
	Extension   string            `json:"extension"`
	Phones      map[string]string `json:"phones"` // name -> number
}

type Message struct {
	From    string `json:"sender_username"`
	Group   string `json:"group_name"`
	Content string `json:"content"`
	At      string `json:"created_at"`
}

type Letter struct {
	ID       int    `json:"id"` // its place in the list, from 1, when not set
	From     string `json:"from_name"`
	Addr     string `json:"from_addr"`
	To       string `json:"to"`
	Subject  string `json:"subject"`
	Date     string `json:"date"`
	Seen     bool   `json:"seen"`
	Answered bool   `json:"answered"`
	Snippet  string `json:"snippet"`
	// Only an opened message has these.
	Text  string            `json:"text,omitempty"`
	Files map[string]string `json:"files,omitempty"` // name -> what is in it
}

// letters is the mail with its numbers filled in.
func (s *Staff) letters() []Letter {
	out := slices.Clone(s.Mail)
	for i := range out {
		if out[i].ID == 0 {
			out[i].ID = i + 1
		}
	}
	return out
}

type Meeting struct {
	StartedAt string   `json:"started_at"`
	Speakers  []string `json:"speakers"`
}

type Page struct {
	Path  string `json:"path"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

type Appointment struct {
	Title    string `json:"title"`
	Calendar string `json:"calendar"`
	Start    string `json:"start"`
	AllDay   bool   `json:"all_day"`
}

type Labeled struct {
	Value string `json:"value"`
}

type Contact struct {
	Name         string    `json:"name"`
	Organization string    `json:"organization"`
	Phones       []Labeled `json:"phones"`
	Emails       []Labeled `json:"emails"`
}

type Card struct {
	Title    string `json:"title"`
	Assignee string `json:"assignee"`
	Due      string `json:"due"`
}

type Column struct {
	Name  string `json:"name"`
	Cards []Card `json:"cards"`
}

type Board struct {
	ID      int      `json:"id"`
	Name    string   `json:"name"`
	Columns []Column `json:"columns"`
}

func fileNames(l Letter) []string { return slices.Sorted(maps.Keys(l.Files)) }

// attachment serves one attachment of a message, as bytes.
func (s *State) attachment(w http.ResponseWriter, id, n string) {
	for _, l := range s.Staff.letters() {
		names := fileNames(l)
		if i, err := strconv.Atoi(n); strconv.Itoa(l.ID) == id && err == nil && i >= 0 && i < len(names) && !slices.Contains(s.Staff.Denied, "email") {
			io.WriteString(w, l.Files[names[i]])
			return
		}
	}
	w.WriteHeader(http.StatusNotFound)
}

// matches is whether any of the words is in the text.
func matches(text, words string) bool {
	split := func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }
	return slices.ContainsFunc(strings.FieldsFunc(strings.ToLower(words), split), func(w string) bool { return strings.Contains(strings.ToLower(text), w) })
}

// staffPage answers the portal pages, or nil if there is no such page.
func (s *State) staffPage(r *http.Request) (any, int) {
	type m = map[string]any
	path, q := r.URL.Path, r.URL.Query().Get("q")
	me := &s.Staff
	denied := func(id string) bool { return slices.Contains(me.Denied, id) }
	gate := func(id string, page any) (any, int) {
		if denied(id) {
			return nil, http.StatusForbidden
		}
		return page, http.StatusOK
	}
	switch {
	case path == "/api/internal/access":
		if denied(r.URL.Query().Get("module")) {
			return nil, http.StatusForbidden
		}
		return nil, http.StatusNoContent
	case path == "/api/portal/me":
		return m{"username": me.Username, "groups": me.Groups}, http.StatusOK
	case path == "/api/portal/modules":
		// Only features with their own service are listed, the never
		// installed ones too; the platform's own pages are named apart.
		up := func(id string) bool { return me.Running[id] && !denied(id) }
		modules := map[string]bool{}
		for _, id := range []string{"ai-assistant", "assets", "chat", "email", "meeting-transcripts", "network-devices", "office", "tasks", "voip", "wiki"} {
			modules[id] = up(id)
		}
		files := ""
		if up("fileshare-webdav") {
			files = "files.company.test"
		}
		return m{"modules": modules, "denied": me.Denied, "fileshare_hostname": files,
			"calendar_available": up("calendar-radicale"), "contacts_available": up("contacts-radicale")}, http.StatusOK
	case path == "/api/portal/wiki/passages":
		found := []Page{}
		for _, p := range me.Pages {
			if matches(p.Title+" "+p.Text, q) {
				found = append(found, p)
			}
		}
		return gate("wiki", m{"passages": found})
	case path == "/api/portal/files/search":
		found := []m{}
		for _, f := range me.Files {
			// The name alone, and the words as one piece, as the real search does.
			if strings.Contains(strings.ToLower(f[strings.LastIndex(f, "/")+1:]), strings.ToLower(q)) {
				found = append(found, m{"name": f})
			}
		}
		return gate("fileshare-webdav", m{"results": found, "partial": false})
	case path == "/api/portal/files":
		return gate("fileshare-webdav", m{"items": listing(me.Files, r.URL.Query().Get("path"))})
	case path == "/api/portal/files/recent":
		found := []m{}
		for _, f := range me.Files {
			found = append(found, m{"name": f, "size": len(me.Content[f])})
		}
		return gate("fileshare-webdav", m{"files": found})
	case path == "/api/portal/files/trash":
		found := []m{}
		for _, f := range me.Trash {
			found = append(found, m{"name": f})
		}
		return gate("fileshare-webdav", m{"items": found})
	case path == "/api/portal/wiki/pages":
		return gate("wiki", m{"pages": me.Pages})
	case path == "/api/portal/chat/unread":
		return gate("chat", m{"counts": me.Unread})
	case path == "/api/portal/chat/groups":
		list := []m{}
		for id, name := range me.ChatGroups {
			n, _ := strconv.Atoi(id)
			list = append(list, m{"id": n, "name": name})
		}
		return gate("chat", m{"groups": list})
	case path == "/api/portal/chat/search":
		found := []Message{}
		for _, msg := range me.Messages {
			if matches(msg.Content, q) {
				found = append(found, msg)
			}
		}
		return gate("chat", m{"messages": found})
	case path == "/api/portal/email/setup":
		accounts := []m{}
		if me.MailAccount {
			accounts = append(accounts, m{"id": 1})
		}
		return gate("email", m{"configured": true, "accounts": accounts})
	case path == "/api/portal/email/accounts/1/folders":
		return gate("email", []m{{"id": 7, "role": "inbox"}})
	case path == "/api/portal/email/messages":
		found := []m{}
		for _, l := range me.letters() {
			if q == "" && r.URL.Query().Get("folder") == "7" || q != "" && matches(l.From+" "+l.Addr+" "+l.Subject+" "+l.Snippet+" "+l.Text, q) {
				found = append(found, m{"id": l.ID, "account_id": 1, "from_name": l.From, "from_addr": l.Addr, "to": l.To, "subject": l.Subject,
					"date": l.Date, "seen": l.Seen, "answered": l.Answered, "has_files": len(l.Files) > 0, "snippet": l.Snippet})
			}
		}
		return gate("email", m{"messages": found})
	case strings.HasPrefix(path, "/api/portal/email/messages/"):
		id, _, _ := strings.Cut(strings.TrimPrefix(path, "/api/portal/email/messages/"), "/")
		for _, l := range me.letters() {
			if strconv.Itoa(l.ID) != id {
				continue
			}
			files := []m{}
			for n, name := range fileNames(l) {
				files = append(files, m{"n": n, "name": name, "size": len(l.Files[name])})
			}
			return gate("email", m{"id": l.ID, "account_id": 1, "subject": l.Subject, "date": l.Date, "to": l.To,
				"from": m{"name": l.From, "email": l.Addr}, "text": l.Text, "files": files})
		}
		return nil, http.StatusNotFound
	case path == "/api/portal/transcripts/list":
		return gate("meeting-transcripts", m{"transcripts": me.Meetings})
	case path == "/api/portal/voip/me":
		if me.Extension == "" {
			return gate("voip", m{"extension": nil})
		}
		return gate("voip", m{"extension": m{"number": me.Extension, "password": "sip-secret-1234"}})
	case path == "/api/portal/voip/directory":
		list := []m{}
		for name, number := range me.Phones {
			list = append(list, m{"name": name, "number": number})
		}
		return gate("voip", m{"entries": list})
	case path == "/api/portal/calendar/events":
		return gate("calendar-radicale", m{"available": me.Running["calendar-radicale"], "events": me.Events})
	case path == "/api/portal/contacts":
		return gate("contacts-radicale", m{"available": me.Running["contacts-radicale"], "contacts": me.Contacts})
	case path == "/api/portal/tasks/boards":
		list := []m{}
		for _, b := range me.Boards {
			list = append(list, m{"id": b.ID, "name": b.Name})
		}
		return gate("tasks", list)
	}
	if id, ok := strings.CutPrefix(path, "/api/portal/tasks/boards/"); ok {
		for _, b := range me.Boards {
			if strconv.Itoa(b.ID) == id {
				return gate("tasks", b)
			}
		}
	}
	return nil, http.StatusNotFound
}

// listing is what a folder of the share holds; the top holds the folders.
func listing(paths []string, folder string) []map[string]any {
	seen, items := map[string]bool{}, []map[string]any{}
	for _, p := range paths {
		if folder != "" {
			rest, ok := strings.CutPrefix(p, folder+"/")
			if !ok {
				continue
			}
			p = rest
		}
		name, _, deeper := strings.Cut(p, "/")
		if !seen[name] {
			seen[name] = true
			items = append(items, map[string]any{"name": name, "dir": deeper})
		}
	}
	return items
}

func (s *State) download(w http.ResponseWriter, path string) {
	switch {
	case slices.Contains(s.Staff.Denied, "fileshare-webdav"):
		w.WriteHeader(http.StatusForbidden)
	case !slices.Contains(s.Staff.Files, path):
		w.WriteHeader(http.StatusNotFound)
	default:
		io.WriteString(w, s.Staff.Content[path])
	}
}
