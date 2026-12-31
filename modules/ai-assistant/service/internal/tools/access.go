package tools

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"it-platform/ai/internal/platform"
)

var access = Tool{
	Name: "access", Role: platform.Admin, run: runAccess,
	About: "what a person may use, or who may use a feature",
	Params: []Param{
		{Name: "person", About: "first name, full name or username"},
		{Name: "feature", About: "id or name of a feature"},
	},
}

// rules is /api/access: which features have tick boxes, and which are off.
type rules struct {
	Modules []struct {
		ID string `json:"id"`
	} `json:"modules"`
	Off []platform.GroupOff `json:"off"`
}

func (r rules) governs(id string) bool {
	return slices.ContainsFunc(r.Modules, func(m struct {
		ID string `json:"id"`
	}) bool {
		return m.ID == id
	})
}

func (c *call) may(r rules, u platform.User, m platform.Module) {
	switch {
	case !r.governs(m.ID):
		c.add(platform.StatusUnknown, "access_not_by_group", "module", m.Name)
	case platform.Allowed(u, m.ID, r.Off):
		c.add(platform.StatusOK, "access_allowed", "person", name(u), "module", m.Name)
	default:
		c.add(platform.StatusProblem, "access_refused", "person", name(u), "module", m.Name, "groups", strings.Join(u.Groups, ", "))
	}
}

func runAccess(ctx context.Context, c *call) error {
	person, wanted := c.args["person"], c.args["feature"]
	if person == "" && wanted == "" {
		return fmt.Errorf("%w: access needs a person or a feature", ErrBadArgs)
	}
	users, ok := c.users(ctx)
	if !ok {
		return nil
	}
	var who platform.User
	if person != "" {
		found := meant(users, person)
		switch len(found) {
		case 0:
			c.add(platform.StatusUnknown, "no_account", "name", person)
			return nil
		case 1:
			who = found[0]
		default:
			names := make([]string, len(found))
			for i, u := range found {
				names[i] = name(u) + " (" + u.Username + ")"
			}
			c.add(platform.StatusUnknown, "which_person", "name", person, "names", listed(names))
			return nil
		}
		if who.Disabled {
			c.add(platform.StatusProblem, "disabled", "person", name(who))
		}
	}
	var r rules
	if wanted == "" {
		modules, ok := c.modules(ctx)
		if !ok || !c.read(ctx, "access", "/api/access", &r) {
			return nil
		}
		for _, m := range modules {
			if m.Status != "not_installed" && r.governs(m.ID) {
				c.may(r, who, m)
			}
		}
		return nil
	}
	m, ok := c.feature(ctx, wanted)
	switch {
	case !ok:
	case m.Status == "not_installed":
		c.add(platform.StatusInfo, "not_installed", "module", m.Name)
	case !c.read(ctx, "access", "/api/access", &r):
	case person != "":
		c.may(r, who, m)
	case !r.governs(m.ID):
		c.add(platform.StatusUnknown, "access_not_by_group", "module", m.Name)
	default:
		var yes, no []string
		for _, u := range users {
			if !u.Disabled && platform.Allowed(u, m.ID, r.Off) {
				yes = append(yes, name(u))
			} else {
				no = append(no, name(u))
			}
		}
		for _, list := range []struct {
			code  string
			names []string
		}{{"people_allowed", yes}, {"people_refused", no}} {
			if len(list.names) > 0 {
				c.add(platform.StatusInfo, list.code, "module", m.Name, "count", strconv.Itoa(len(list.names)), "names", listed(list.names))
			}
		}
	}
	return nil
}
