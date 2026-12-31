package tools

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"it-platform/ai/internal/platform"
)

const auditPage = 200

var whoChanged = Tool{
	Name: "who_changed", Role: platform.Admin, run: runWhoChanged,
	About: "the audit log: who changed what and when, newest first",
	Params: []Param{
		{Name: "about", About: "only actions on this account, feature or kind of thing; sign-ins that worked are left out unless you write sign in"},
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
	about, ok := c.aboutMatcher(ctx, c.args["about"])
	if !ok {
		return nil
	}
	by, ok := c.personMatcher(ctx, c.args["person"])
	if !ok {
		return nil
	}
	// Sign-ins that worked change nothing: they are shown only when asked
	// about. Then the other words of about narrow them.
	rest, signIns := aboutSignIns(c.args["about"])
	signInAbout, ok := c.aboutMatcher(ctx, rest)
	if !ok {
		return nil
	}
	found := 0
	for _, e := range page.Entries {
		if e.Action == "module-logs" { // a read, which this assistant also does
			continue
		}
		action := strings.TrimPrefix(e.Action, "portal-")
		signIn := action == "login" || action == "login-failed" || action == "login-blocked"
		if signIns && signIn {
			if !signInAbout(e.Action+" "+e.Target+" "+e.Actor) || !by(e.Actor, e.Actor) {
				continue
			}
		} else if action == "login" && e.Status < 400 {
			continue
		}
		actor, code := e.Actor, "change"
		if e.ActorKind == "admin" {
			actor = "the administrator" // the actor is an email address
		}
		switch {
		// The address on a failed sign-in is whatever a stranger typed.
		case e.Action == "login-failed":
			actor, code = "", "admin_sign_in_failed"
		case e.Action == "login-blocked":
			actor, code = "", "admin_sign_in_blocked"
		case e.Status >= 500:
			code = "change_failed"
		case e.Status >= 400:
			code = "change_refused"
		}
		if !(signIns && signIn) && (!about(e.Action+" "+e.Target) || !by(e.Actor, actor)) {
			continue
		}
		c.add(platform.StatusInfo, code, "at", seconds(e.At), "actor", actor, "what", strings.TrimSpace(e.Action+" "+e.Target))
		found++
	}
	if found == 0 {
		var looked []string
		if v := c.args["about"]; v != "" {
			looked = append(looked, "about "+v)
		}
		if v := c.args["person"]; v != "" {
			looked = append(looked, "by "+v)
		}
		looked = append(looked, "last "+strconv.Itoa(days)+" days")
		c.add(platform.StatusInfo, "no_changes", "filter", strings.Join(looked, ", "))
	}
	return nil
}

// aboutSignIns reports whether about asks for sign-ins, and what else it says.
func aboutSignIns(about string) (rest string, asked bool) {
	words := platform.Words(about)
	in := slices.Contains(words, "in")
	var others []string
	for _, w := range words {
		switch {
		case w == "sign" || w == "signin" || w == "signins" || w == "login" || w == "logins" || w == "log" && in:
			asked = true
		case w != "in" && w != "ins":
			others = append(others, w)
		}
	}
	return strings.Join(others, " "), asked
}

// aboutMatcher tells whether an entry is about what was asked: by its words,
// or by the id of the feature they name.
func (c *call) aboutMatcher(ctx context.Context, about string) (func(string) bool, bool) {
	if about == "" {
		return func(string) bool { return true }, true
	}
	modules, ok := c.modules(ctx)
	if !ok {
		return nil, false
	}
	words := platform.Words(about)
	m, feature := findModule(modules, about)
	return func(entry string) bool {
		all := platform.Words(entry)
		return within(words, all) || feature && within(platform.Words(m.ID), all)
	}, true
}

// personMatcher takes a username, a full name or "administrator".
func (c *call) personMatcher(ctx context.Context, person string) (func(actor, shown string) bool, bool) {
	if person == "" {
		return func(string, string) bool { return true }, true
	}
	users, ok := c.users(ctx)
	if !ok {
		return nil, false
	}
	var usernames []string
	for _, u := range matching(users, person) {
		usernames = append(usernames, u.Username)
	}
	return func(actor, shown string) bool {
		return slices.Contains(usernames, actor) || contains(actor, person) || shown != "" && contains(shown, person)
	}, true
}
