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
	maxSnip  = 300 // of one wiki page's text
	maxAhead = 60  // days of calendar
)

// names are the features as people know them.
var featureNames = map[string]string{
	"wiki": "Wiki", "chat": "Chat", "tasks": "Tasks", "ai-assistant": "AI Assistant", "fileshare-webdav": "Files",
	"calendar-radicale": "Calendar", "contacts-radicale": "Contacts", "email": "Email", "meeting-transcripts": "Meeting Transcripts",
}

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
	var found struct {
		Passages []struct {
			Title string `json:"title"`
			Text  string `json:"text"`
		} `json:"passages"`
	}
	if err := c.s.At(c.s.Wiki).JSON(ctx, "/api/portal/wiki/passages?q="+url.QueryEscape(c.args["words"]), &found); err != nil {
		c.failed("wiki", err)
		return nil
	}
	for i, p := range found.Passages {
		if i == 3 {
			break
		}
		c.add(platform.StatusInfo, "wiki_page", "title", p.Title, "text", cut(p.Text, maxSnip))
	}
	if len(found.Passages) == 0 {
		c.add(platform.StatusInfo, "no_wiki_page", "words", c.args["words"])
	}
	return nil
}

var staffFiles = Tool{
	Name: "files", Role: platform.Staff, run: runFiles,
	About:  "find your files and folders by name; their contents are not read",
	Params: []Param{{Name: "name", About: "part of the name", Required: true}},
}

func runFiles(ctx context.Context, c *call) error {
	if !c.allowed(ctx, "files", "fileshare-webdav") {
		return nil
	}
	var found struct {
		Results []struct {
			Name string `json:"name"`
		} `json:"results"`
		Partial bool `json:"partial"`
	}
	if !c.read(ctx, "files", "/api/portal/files/search?q="+url.QueryEscape(c.args["name"]), &found) {
		return nil
	}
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
	}
	return nil
}

var staffCalendar = Tool{
	Name: "calendar", Role: platform.Staff, run: runCalendar,
	About: "what is coming in your calendar and the company's",
	Params: []Param{
		{Name: "words", About: "only events with these words; empty for all"},
		{Name: "days", About: "how far ahead, 1 to 60; 14 if empty"},
	},
}

func runCalendar(ctx context.Context, c *call) error {
	days, err := c.days(14, maxAhead)
	if err != nil {
		return err
	}
	if !c.allowed(ctx, "calendar", "calendar-radicale") {
		return nil
	}
	now := time.Now().UTC()
	from := now.Truncate(24 * time.Hour)
	var page struct {
		Available bool `json:"available"`
		Events    []struct {
			Title    string `json:"title"`
			Calendar string `json:"calendar"`
			Start    string `json:"start"`
		} `json:"events"`
	}
	path := "/api/portal/calendar/events?start=" + url.QueryEscape(from.Format(time.RFC3339)) + "&end=" + url.QueryEscape(from.AddDate(0, 0, days).Format(time.RFC3339))
	if !c.read(ctx, "calendar", path, &page) {
		return nil
	}
	if !page.Available {
		c.add(platform.StatusUnknown, "unreadable", "part", "calendar")
		return nil
	}
	slices.SortStableFunc(page.Events, func(a, b struct {
		Title    string `json:"title"`
		Calendar string `json:"calendar"`
		Start    string `json:"start"`
	}) int {
		return strings.Compare(a.Start, b.Start)
	})
	found := 0
	for _, e := range page.Events {
		if words := c.args["words"]; words != "" && !within(platform.Words(words), platform.Words(e.Title)) {
			continue
		}
		if found++; found <= maxFound {
			c.add(platform.StatusInfo, "event", "at", seconds(e.Start), "title", e.Title)
		}
	}
	if found > maxFound {
		c.add(platform.StatusUnknown, "left_out", "count", strconv.Itoa(found-maxFound))
	}
	if found == 0 {
		c.add(platform.StatusInfo, "no_events", "days", strconv.Itoa(days))
	}
	return nil
}

var staffTasks = Tool{
	Name: "tasks", Role: platform.Staff, run: runTasks,
	About: "the task cards assigned to you, and when they are due",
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
	type mine struct{ title, board, column, due string }
	var found []mine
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
			continue
		}
		for _, column := range board.Columns {
			for _, card := range column.Cards {
				if strings.EqualFold(card.Assignee, me.Username) {
					found = append(found, mine{card.Title, board.Name, column.Name, card.Due})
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
	for i, t := range found {
		if i == maxFound {
			c.add(platform.StatusUnknown, "left_out", "count", strconv.Itoa(len(found)-maxFound))
			break
		}
		if t.due == "" {
			c.add(platform.StatusInfo, "my_task_no_date", "title", t.title, "board", t.board, "column", t.column)
		} else {
			c.add(platform.StatusInfo, "my_task", "title", t.title, "board", t.board, "column", t.column, "due", t.due)
		}
	}
	if len(found) == 0 {
		c.add(platform.StatusInfo, "no_tasks")
	}
	return nil
}

var staffContacts = Tool{
	Name: "contacts", Role: platform.Staff, run: runContacts,
	About:  "phone numbers and addresses from your address book and the company's",
	Params: []Param{{Name: "name", About: "a person or a company", Required: true}},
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
	found := 0
	for _, p := range page.Contacts {
		if !within(wanted, platform.Words(p.Name+" "+p.Organization)) {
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
	}
	return nil
}

var myFeatures = Tool{
	Name: "my_features", Role: platform.Staff, run: runMyFeatures,
	About: "which features you have, and whether each is working now",
}

func runMyFeatures(ctx context.Context, c *call) error {
	var page struct {
		Modules map[string]bool `json:"modules"`
		Denied  []string        `json:"denied"`
	}
	if !c.read(ctx, "modules", "/api/portal/modules", &page) {
		return nil
	}
	var ids []string
	for id := range page.Modules {
		if !slices.Contains(page.Denied, id) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		if page.Modules[id] {
			c.add(platform.StatusOK, "feature_ready", "module", featureName(id))
		} else {
			c.add(platform.StatusProblem, "feature_off", "module", featureName(id))
		}
	}
	for _, id := range page.Denied {
		c.add(platform.StatusProblem, "feature_denied", "module", featureName(id))
	}
	return nil
}
