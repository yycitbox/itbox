package tools

import (
	"context"
	"log"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"it-platform/ai/internal/platform"
)

// What a member of staff can have looked through. Every read is of their own
// portal pages with their own session, so it shows them nothing they could not
// open themselves. A feature their groups don't have is not read at all: the
// wiki and tasks services are asked directly, past the proxy that would refuse.

const (
	maxFound = 8
	maxAhead = 60 // days of calendar
)

// names are the features as people know them.
var featureNames = map[string]string{
	"wiki": "Wiki", "chat": "Chat", "tasks": "Tasks", "ai-assistant": "AI Assistant", "fileshare-webdav": "Files",
	"calendar-radicale": "Calendar", "contacts-radicale": "Contacts", "email": "Email", "meeting-transcripts": "Meeting Transcripts", "voip": "Phone",
}

// The features a member of staff has pages for, in the order they are told.
var staffFeatures = []string{"wiki", "fileshare-webdav", "calendar-radicale", "contacts-radicale", "tasks", "chat", "email", "meeting-transcripts", "voip"}

func featureName(id string) string {
	if n := featureNames[id]; n != "" {
		return n
	}
	return id
}

// allowed asks the platform whether this person has the feature, and says so
// if not.
func (c *call) allowed(ctx context.Context, part, module string) bool {
	if err := c.s.Allowed(ctx, module); err != nil {
		c.failed(part, err)
		return false
	}
	return true
}

var staffWiki = Tool{
	Name: "wiki", Role: platform.Staff, run: runWiki,
	About:  "parts of the company wiki pages you may read that bear on some words",
	Params: []Param{{Name: "words", About: "what to look for", Required: true}},
}

func runWiki(ctx context.Context, c *call) error {
	if !c.allowed(ctx, "wiki", "wiki") {
		return nil
	}
	// The wiki service already keeps the parts that bear on the words short
	// enough for a model, so they are not cut again here.
	var found struct {
		Passages []struct {
			Path  string `json:"path"`
			Title string `json:"title"`
			Text  string `json:"text"`
		} `json:"passages"`
	}
	if err := c.s.At(c.s.Wiki).JSON(ctx, "/api/portal/wiki/passages?q="+url.QueryEscape(c.args["words"]), &found); err != nil {
		c.failed("wiki", err)
		return nil
	}
	for _, p := range found.Passages {
		c.add(platform.StatusInfo, "wiki_page", "title", p.Title, "path", p.Path, "text", p.Text)
	}
	if len(found.Passages) == 0 {
		c.add(platform.StatusInfo, "no_wiki_page", "words", c.args["words"])
	}
	return nil
}

var staffFiles = Tool{
	Name: "files", Role: platform.Staff, run: runFiles,
	About: "your files and folders: listed, or found by name; their contents are not read",
	Params: []Param{
		{Name: "name", About: "part of a name; empty to list the folders"},
		{Name: "show", About: "recent for the newest, trash for deleted; empty otherwise"},
	},
}

type entry struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Dir   bool   `json:"dir"`
}

func named(all []entry) []string {
	var names []string
	for _, e := range all {
		if e.Dir {
			e.Name += "/"
		}
		names = append(names, e.Name)
	}
	return names
}

// folder is what one folder holds; the empty path is the top.
func (c *call) folder(ctx context.Context, path string) ([]entry, bool) {
	var page struct {
		Items []entry `json:"items"`
	}
	ok := c.read(ctx, "files", "/api/portal/files?path="+url.QueryEscape(path), &page)
	return page.Items, ok
}

const maxFolders = 8

func (c *call) listFiles(ctx context.Context) {
	top, ok := c.folder(ctx, "")
	if !ok {
		return
	}
	for i, f := range top {
		if i == maxFolders {
			c.add(platform.StatusUnknown, "search_partial")
			break
		}
		items, ok := c.folder(ctx, f.Name)
		if !ok {
			continue
		}
		title := f.Label
		if title == "" {
			title = f.Name
		}
		if len(items) == 0 {
			c.add(platform.StatusInfo, "folder_empty", "folder", title)
			continue
		}
		c.add(platform.StatusInfo, "folder_list", "folder", title, "names", joined(named(items)))
	}
}

// closeFiles are the names that are nearly what was asked for, a folder deep.
func (c *call) closeFiles(ctx context.Context, wanted []string) []string {
	top, ok := c.folder(ctx, "")
	if !ok {
		return nil
	}
	var close, inside []string
	look := func(path string) {
		items, _ := c.folder(ctx, path)
		for _, f := range items {
			full := path + "/" + f.Name
			if closeTo(wanted, f.Name) {
				close = append(close, full)
			}
			if f.Dir {
				inside = append(inside, full)
			}
		}
	}
	for _, f := range top[:min(len(top), maxFolders)] {
		look(f.Name)
	}
	for _, path := range inside[:min(len(inside), 2*maxFolders)] {
		look(path)
	}
	return close[:min(len(close), 3)]
}

func runFiles(ctx context.Context, c *call) error {
	if !c.allowed(ctx, "files", "fileshare-webdav") {
		return nil
	}
	switch c.args["show"] {
	case "trash", "recent":
		var page struct {
			Items []entry `json:"items"`
			Files []entry `json:"files"`
		}
		show := c.args["show"]
		if !c.read(ctx, "files", "/api/portal/files/"+show, &page) {
			return nil
		}
		all := append(page.Items, page.Files...)
		code := map[string]string{"trash": "trash_list", "recent": "recent_list"}[show]
		if len(all) == 0 {
			c.add(platform.StatusInfo, "no_"+code)
			return nil
		}
		c.add(platform.StatusInfo, code, "names", joined(named(all)))
		return nil
	}
	words := platform.Words(c.args["name"])
	narrow := slices.DeleteFunc(slices.Clone(words), func(w string) bool { return slices.Contains(anyFile, w) })
	wanted := slices.DeleteFunc(slices.Clone(narrow), func(w string) bool { return slices.Contains(kinds, w) })
	if len(wanted) == 0 {
		c.listFiles(ctx)
		return nil
	}
	var found struct {
		Results []entry `json:"results"`
		Partial bool    `json:"partial"`
	}
	// The platform looks for one unbroken piece of a name, so it is asked for
	// the longest word and the rest are checked here.
	ask := slices.MaxFunc(wanted, func(a, b string) int { return len(a) - len(b) })
	if !c.read(ctx, "files", "/api/portal/files/search?q="+url.QueryEscape(ask), &found) {
		return nil
	}
	found.Results = slices.DeleteFunc(found.Results, func(f entry) bool {
		path := strings.ToLower(f.Name)
		return slices.ContainsFunc(narrow, func(w string) bool { return !strings.Contains(path, w) })
	})
	for i, f := range found.Results {
		if i == maxFound {
			c.add(platform.StatusUnknown, "left_out", "count", strconv.Itoa(len(found.Results)-maxFound))
			break
		}
		c.add(platform.StatusInfo, "file_found", "path", f.Name)
	}
	if found.Partial {
		c.add(platform.StatusUnknown, "search_partial")
	}
	if len(found.Results) == 0 {
		c.add(platform.StatusInfo, "no_file_found", "name", c.args["name"])
		// What is nearly that, or what there is: better than a bare no.
		if close := c.closeFiles(ctx, wanted); len(close) > 0 {
			for _, path := range close {
				c.add(platform.StatusInfo, "file_close", "path", path)
			}
		} else {
			c.listFiles(ctx)
		}
	}
	return nil
}

var staffCalendar = Tool{
	Name: "calendar", Role: platform.Staff, run: runCalendar,
	About: "events in your calendar and the company's, ahead or past",
	Params: []Param{
		{Name: "words", About: "only events with these words; empty for all"},
		{Name: "days", About: "how far, 1 to 60; 14 if empty"},
		{Name: "past", About: "yes to look back instead of ahead"},
	},
}

// Words that say when: an event is not named by them.
var whenWords = []string{"today", "tomorrow", "yesterday", "tonight", "this", "next", "last", "week", "month", "upcoming", "امروز", "فردا", "دیروز", "هفته", "hoy", "mañana", "semana", "aujourd", "hui", "demain", "semaine"}

func runCalendar(ctx context.Context, c *call) error {
	days, err := c.days(14, maxAhead)
	if err != nil {
		return err
	}
	if !c.allowed(ctx, "calendar", "calendar-radicale") {
		return nil
	}
	now := time.Now()
	from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	to := from.AddDate(0, 0, days)
	if c.args["past"] == "yes" {
		from, to = from.AddDate(0, 0, -days), from.AddDate(0, 0, 1)
	}
	type event struct {
		Title  string `json:"title"`
		Start  string `json:"start"`
		AllDay bool   `json:"all_day"`
	}
	var page struct {
		Available bool    `json:"available"`
		Events    []event `json:"events"`
	}
	path := "/api/portal/calendar/events?start=" + url.QueryEscape(from.UTC().Format(time.RFC3339)) + "&end=" + url.QueryEscape(to.UTC().Format(time.RFC3339))
	if !c.read(ctx, "calendar", path, &page) {
		return nil
	}
	if !page.Available {
		c.add(platform.StatusUnknown, "unreadable", "part", "calendar")
		return nil
	}
	slices.SortStableFunc(page.Events, func(a, b event) int { return strings.Compare(a.Start, b.Start) })
	found := 0
	for _, e := range page.Events {
		named := slices.DeleteFunc(platform.Words(c.args["words"]), func(w string) bool { return slices.Contains(whenWords, w) })
		if len(named) > 0 && !within(named, platform.Words(e.Title)) {
			continue
		}
		if found++; found > maxFound {
			continue
		}
		// An all-day event is a date, with no time zone. Any other is said in
		// the server's own time, with its offset.
		if at, err := time.Parse(time.RFC3339, e.Start); e.AllDay && len(e.Start) >= 10 {
			c.add(platform.StatusInfo, "event_all_day", "day", e.Start[:10], "title", e.Title)
		} else if err == nil {
			c.add(platform.StatusInfo, "event", "at", at.In(time.Local).Format(time.RFC3339), "title", e.Title)
		}
	}
	switch {
	case found > maxFound:
		c.add(platform.StatusUnknown, "left_out", "count", strconv.Itoa(found-maxFound))
	case found == 0 && len(page.Events) > 0:
		c.add(platform.StatusInfo, "no_event_words", "words", c.args["words"], "days", strconv.Itoa(days))
	case found == 0:
		code := "no_events"
		if c.args["past"] == "yes" {
			code = "no_past_events"
		}
		c.add(platform.StatusInfo, code, "days", strconv.Itoa(days))
	}
	return nil
}

var staffTasks = Tool{
	Name: "tasks", Role: platform.Staff, run: runTasks,
	About:  "task cards on your boards: yours, a colleague's, or all of them, and when they are due",
	Params: []Param{{Name: "who", About: "empty for your own, all for everyone's, or a colleague's username"}},
}

func runTasks(ctx context.Context, c *call) error {
	if !c.allowed(ctx, "tasks", "tasks") {
		return nil
	}
	var me struct {
		Username string `json:"username"`
	}
	if !c.read(ctx, "tasks", "/api/portal/me", &me) {
		return nil
	}
	tasks := c.s.At(c.s.Tasks)
	var boards []struct {
		ID int64 `json:"id"`
	}
	if err := tasks.JSON(ctx, "/api/portal/tasks/boards", &boards); err != nil {
		c.failed("tasks", err)
		return nil
	}
	who := strings.ToLower(c.args["who"])
	own := who == "" || who == "me" || who == "my" || strings.EqualFold(who, me.Username)
	everyone := who == "all" || who == "everyone"
	type mine struct{ title, board, column, due, who string }
	var found []mine
	unread := false
	var names []string
	for i, b := range boards {
		if i == 20 {
			log.Printf("tool: tasks: only the first 20 boards read")
			c.add(platform.StatusUnknown, "search_partial")
			break
		}
		var board struct {
			Name    string `json:"name"`
			Columns []struct {
				Name  string `json:"name"`
				Cards []struct {
					Title    string `json:"title"`
					Assignee string `json:"assignee"`
					Due      string `json:"due"`
				} `json:"cards"`
			} `json:"columns"`
		}
		if err := tasks.JSON(ctx, "/api/portal/tasks/boards/"+strconv.FormatInt(b.ID, 10), &board); err != nil {
			c.failed("tasks", err)
			unread = true
			continue
		}
		names = append(names, board.Name)
		for _, column := range board.Columns {
			for _, card := range column.Cards {
				assigned := strings.ToLower(card.Assignee)
				wanted := everyone || own && strings.EqualFold(assigned, me.Username) ||
					!own && assigned != "" && slices.ContainsFunc(platform.Words(who), func(w string) bool { return slices.Contains(platform.Words(assigned), w) })
				if wanted {
					found = append(found, mine{card.Title, board.Name, column.Name, card.Due, card.Assignee})
				}
			}
		}
	}
	// Those with a date first, the soonest at the top.
	slices.SortStableFunc(found, func(a, b mine) int {
		if (a.due == "") != (b.due == "") {
			if a.due == "" {
				return 1
			}
			return -1
		}
		return strings.Compare(a.due, b.due)
	})
	if everyone && len(names) > 0 {
		c.add(platform.StatusInfo, "my_boards", "names", joined(names))
	}
	for i, t := range found {
		if i == maxFound {
			c.add(platform.StatusUnknown, "left_out", "count", strconv.Itoa(len(found)-maxFound))
			break
		}
		code, params := "my_task", []string{"title", t.title, "board", t.board, "column", t.column}
		if !own {
			code = "board_task"
			if t.who == "" {
				t.who = "—"
			}
			params = append(params, "who", t.who)
		}
		if t.due == "" {
			code += "_no_date"
		} else {
			params = append(params, "due", t.due)
		}
		c.add(platform.StatusInfo, code, params...)
	}
	switch {
	case len(found) > 0 || unread:
	case own:
		c.add(platform.StatusInfo, "no_tasks")
	default:
		c.add(platform.StatusInfo, "no_board_task", "name", c.args["who"])
	}
	return nil
}

var staffContacts = Tool{
	Name: "contacts", Role: platform.Staff, run: runContacts,
	About:  "phone numbers and addresses from your address book and the company's",
	Params: []Param{{Name: "name", About: "a person or a company; empty to list everyone"}},
}

func runContacts(ctx context.Context, c *call) error {
	if !c.allowed(ctx, "contacts", "contacts-radicale") {
		return nil
	}
	type labeled struct {
		Value string `json:"value"`
	}
	var page struct {
		Available bool `json:"available"`
		Contacts  []struct {
			Name         string    `json:"name"`
			Organization string    `json:"organization"`
			Phones       []labeled `json:"phones"`
			Emails       []labeled `json:"emails"`
		} `json:"contacts"`
	}
	if !c.read(ctx, "contacts", "/api/portal/contacts", &page) {
		return nil
	}
	if !page.Available {
		c.add(platform.StatusUnknown, "unreadable", "part", "contacts")
		return nil
	}
	values := func(all []labeled) string {
		var v []string
		for _, l := range all {
			v = append(v, l.Value)
		}
		return strings.Join(v, ", ")
	}
	wanted := platform.Words(c.args["name"])
	if len(wanted) == 0 {
		var names []string
		for _, p := range page.Contacts {
			names = append(names, p.Name)
		}
		if len(names) == 0 {
			c.add(platform.StatusInfo, "no_contacts")
			return nil
		}
		c.add(platform.StatusInfo, "contact_list", "count", strconv.Itoa(len(names)), "names", joined(names))
		return nil
	}
	found := 0
	var close []string
	for _, p := range page.Contacts {
		if !within(wanted, platform.Words(p.Name+" "+p.Organization)) {
			if closeTo(wanted, p.Name+" "+p.Organization) {
				close = append(close, p.Name)
			}
			continue
		}
		if found++; found > maxFound {
			continue
		}
		reach := strings.Join(slices.DeleteFunc([]string{p.Organization, values(p.Phones), values(p.Emails)}, func(s string) bool { return s == "" }), ", ")
		c.add(platform.StatusInfo, "contact", "name", p.Name, "reach", reach)
	}
	if found > maxFound {
		c.add(platform.StatusUnknown, "left_out", "count", strconv.Itoa(found-maxFound))
	}
	if found == 0 {
		c.add(platform.StatusInfo, "no_contact", "name", c.args["name"])
		if len(close) > 0 {
			c.add(platform.StatusInfo, "contact_close", "names", joined(close))
		}
	}
	return nil
}

var myFeatures = Tool{
	Name: "my_features", Role: platform.Staff, run: runMyFeatures,
	About: "who you are and your groups, which features you have, and whether each is working",
}

// have asks which features are running for this person, and which their
// groups are not given.
func (c *call) have(ctx context.Context) (up map[string]bool, denied []string, ok bool) {
	var page struct {
		Modules  map[string]bool `json:"modules"`
		Denied   []string        `json:"denied"`
		Files    string          `json:"fileshare_hostname"`
		Calendar bool            `json:"calendar_available"`
		Contacts bool            `json:"contacts_available"`
	}
	if !c.read(ctx, "modules", "/api/portal/modules", &page) {
		return nil, nil, false
	}
	// The platform names its own pages apart from the other features.
	up = map[string]bool{"fileshare-webdav": page.Files != "", "calendar-radicale": page.Calendar, "contacts-radicale": page.Contacts}
	for id, running := range page.Modules {
		up[id] = running
	}
	return up, page.Denied, true
}

func runMyFeatures(ctx context.Context, c *call) error {
	var me struct {
		Username string   `json:"username"`
		Groups   []string `json:"groups"`
	}
	if c.read(ctx, "modules", "/api/portal/me", &me) {
		c.add(platform.StatusInfo, "you_are", "name", me.Username, "names", strings.Join(me.Groups, ", "))
	}
	up, denied, ok := c.have(ctx)
	if !ok {
		return nil
	}
	for _, id := range staffFeatures {
		switch {
		case slices.Contains(denied, id):
			c.add(platform.StatusProblem, "feature_denied", "module", featureName(id))
		case up[id]:
			c.add(platform.StatusOK, "feature_ready", "module", featureName(id))
		default:
			// Never installed and stopped look the same from here.
			c.add(platform.StatusInfo, "feature_off", "module", featureName(id))
		}
	}
	return nil
}
