package fakeplatform

import (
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
	Events   []Appointment   `json:"events"`
	Contacts []Contact       `json:"contacts"`
	Boards   []Board         `json:"boards"`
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
		return m{"username": me.Username}, http.StatusOK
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
		return m{"modules": modules, "denied": me.Denied, "file_share_hostname": files,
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
