package tools

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"it-platform/ai/internal/platform"
)

const (
	maxMatches = 5
	maxNames   = 30
)

var findPerson = Tool{
	Name: "find_person", Role: platform.Admin, run: runFindPerson,
	About:  "the accounts matching a name: disabled, locked, groups, last sign-in",
	Params: []Param{{Name: "name", About: "first name, full name or username", Required: true}},
}

// The same name is typed with Arabic or Persian letters.
var oneAlphabet = strings.NewReplacer("ي", "ی", "ك", "ک")

func nameWords(s string) []string { return platform.Words(oneAlphabet.Replace(s)) }

// matching is the accounts whose full name or username has every word of said.
func matching(users []platform.User, said string) []platform.User {
	words := nameWords(said)
	var found []platform.User
	for _, u := range users {
		if strings.EqualFold(said, u.Username) || within(words, nameWords(u.Name)) || within(words, nameWords(u.Username)) {
			found = append(found, u)
		}
	}
	return found
}

// meant narrows the matches when one must be chosen: an exact username wins,
// then an exact full name.
func meant(users []platform.User, said string) []platform.User {
	for _, u := range users {
		if strings.EqualFold(said, u.Username) {
			return []platform.User{u}
		}
	}
	var full []platform.User
	for _, u := range users {
		if slices.Equal(nameWords(said), nameWords(u.Name)) {
			full = append(full, u)
		}
	}
	if len(full) > 0 {
		return full
	}
	return matching(users, said)
}

func name(u platform.User) string {
	if u.Name != "" {
		return u.Name
	}
	return u.Username
}

// listed is the first names of a long list.
func listed(names []string) string {
	if len(names) > maxNames {
		return strings.Join(names[:maxNames], ", ") + ", …"
	}
	return strings.Join(names, ", ")
}

func (c *call) users(ctx context.Context) ([]platform.User, bool) {
	var page struct {
		Available bool            `json:"available"`
		Users     []platform.User `json:"users"`
	}
	if !c.read(ctx, "users", "/api/users", &page) {
		return nil, false
	}
	if !page.Available {
		c.add(platform.StatusUnknown, "no_directory")
		return nil, false
	}
	return page.Users, true
}

func runFindPerson(ctx context.Context, c *call) error {
	users, ok := c.users(ctx)
	if !ok {
		return nil
	}
	found := matching(users, c.args["name"])
	if len(found) == 0 {
		c.add(platform.StatusUnknown, "no_account", "name", c.args["name"])
		return nil
	}
	if len(found) > maxMatches {
		c.add(platform.StatusInfo, "more_accounts", "count", strconv.Itoa(len(found)), "shown", strconv.Itoa(maxMatches))
		found = found[:maxMatches]
	}
	for _, u := range found {
		who := []string{"person", name(u)}
		c.add(platform.StatusInfo, "account", "person", name(u), "username", u.Username, "groups", strings.Join(u.Groups, ", "))
		if u.Disabled {
			c.add(platform.StatusProblem, "disabled", who...)
		} else {
			c.add(platform.StatusOK, "not_disabled", who...)
		}
		if u.Locked {
			c.add(platform.StatusProblem, "locked", who...)
		} else {
			c.add(platform.StatusOK, "not_locked", who...)
		}
		if u.LastLogin != "" {
			c.add(platform.StatusInfo, "last_sign_in", "person", name(u), "when", u.LastLogin)
		} else {
			c.add(platform.StatusInfo, "never_signed_in", who...)
		}
	}
	return nil
}
