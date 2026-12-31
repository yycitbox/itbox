package tools

import (
	"context"
	"strconv"
	"strings"

	"it-platform/ai/internal/platform"
)

const auditPage = 200

var whoChanged = Tool{
	Name: "who_changed", Role: platform.Admin, run: runWhoChanged,
	About: "the audit log: who did what and when, newest first",
	Params: []Param{
		{Name: "about", About: "only actions on this account, feature or kind of thing"},
		{Name: "person", About: "only what this username did"},
		{Name: "days", About: "how far back, 1 to 30; 7 if empty"},
	},
}

func contains(s, part string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(part))
}

func runWhoChanged(ctx context.Context, c *call) error {
	days, err := c.days(7, 30)
	if err != nil {
		return err
	}
	var page struct {
		Entries []struct {
			At        string `json:"at"`
			Actor     string `json:"actor"`
			ActorKind string `json:"actor_kind"`
			Action    string `json:"action"`
			Target    string `json:"target"`
			Status    int    `json:"status"`
		} `json:"entries"`
		Total int `json:"total"`
	}
	if !c.read(ctx, "audit log", "/api/audit?limit="+strconv.Itoa(auditPage)+"&from="+since(days), &page) {
		return nil
	}
	// First, so the limit never drops it: what wasn't read can't be ruled out.
	if page.Total > len(page.Entries) {
		c.add(platform.StatusUnknown, "only_newest_changes", "count", strconv.Itoa(len(page.Entries)), "total", strconv.Itoa(page.Total))
	}
	found := 0
	for _, e := range page.Entries {
		if e.Action == "module-logs" { // a read, which this assistant also does
			continue
		}
		actor := e.Actor
		if e.ActorKind == "admin" {
			actor = "the administrator" // the actor is an email address
		}
		if !contains(actor, c.args["person"]) || !contains(e.Action+" "+e.Target, c.args["about"]) {
			continue
		}
		code := "change"
		if e.Status >= 400 {
			code = "change_refused"
		}
		c.add(platform.StatusInfo, code, "at", seconds(e.At), "actor", actor, "what", strings.TrimSpace(e.Action+" "+e.Target))
		found++
	}
	if found == 0 {
		c.add(platform.StatusInfo, "no_changes")
	}
	return nil
}
