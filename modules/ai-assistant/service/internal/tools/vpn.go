package tools

import (
	"context"
	"strings"
	"time"

	"it-platform/ai/internal/platform"
)

// The group a device is in once the administrator has approved it.
const approvedGroup = "vpn-approved"

var vpn = Tool{
	Name: "vpn", Role: platform.Admin, run: runVPN,
	About:  "who has VPN access, and devices waiting for approval",
	Params: []Param{{Name: "person", About: "only this person; empty for everyone"}},
}

func runVPN(ctx context.Context, c *call) error {
	var page struct {
		Available bool `json:"available"`
		Users     []struct {
			Username     string `json:"username"`
			Name         string `json:"name"`
			HasAccess    bool   `json:"has_access"`
			KeyExpiresAt string `json:"key_expires_at"`
		} `json:"users"`
		Devices []struct {
			Name     string `json:"name"`
			LastSeen string `json:"last_seen"`
			Groups   []struct {
				Name string `json:"name"`
			} `json:"groups"`
		} `json:"devices"`
	}
	if !c.read(ctx, "VPN", "/api/vpn/users", &page) {
		return nil
	}
	if !page.Available {
		c.add(platform.StatusUnknown, "vpn_unavailable")
		return nil
	}
	wanted := map[string]bool{}
	var users []platform.User
	for _, u := range page.Users {
		users = append(users, platform.User{Username: u.Username, Name: u.Name})
	}
	if person := c.args["person"]; person != "" {
		for _, u := range matching(users, person) {
			wanted[u.Username] = true
		}
		if len(wanted) == 0 {
			c.add(platform.StatusUnknown, "no_account", "name", person)
			return nil
		}
	}
	// Waiting devices first: they are what needs doing.
	for _, d := range page.Devices {
		approved, owner, username := false, "", ""
		for _, g := range d.Groups {
			approved = approved || g.Name == approvedGroup
			// A device joins its person's own group.
			if found, ok := strings.CutPrefix(g.Name, "user-"); ok {
				username, owner = found, found
			}
		}
		for _, u := range users {
			if u.Username == username {
				owner = name(u)
			}
		}
		switch {
		case approved || len(wanted) > 0 && !wanted[username]:
		case owner != "":
			c.add(platform.StatusProblem, "device_waiting_of", "device", d.Name, "person", owner, "when", d.LastSeen)
		default:
			c.add(platform.StatusProblem, "device_waiting", "device", d.Name, "when", d.LastSeen)
		}
	}
	with := 0
	for _, u := range page.Users {
		if len(wanted) > 0 && !wanted[u.Username] {
			continue
		}
		who := name(platform.User{Username: u.Username, Name: u.Name})
		switch {
		// The key only adds a device: one already added does not expire with it.
		case u.HasAccess && u.KeyExpiresAt != "":
			code := "vpn_access_until"
			if expires, err := time.Parse(time.RFC3339, u.KeyExpiresAt); err == nil && expires.Before(time.Now()) {
				code = "vpn_access_key_expired"
			}
			c.add(platform.StatusInfo, code, "person", who, "until", u.KeyExpiresAt)
		case u.HasAccess:
			c.add(platform.StatusInfo, "vpn_access", "person", who)
		case len(wanted) > 0:
			c.add(platform.StatusInfo, "vpn_no_access", "person", who)
			continue
		default:
			continue
		}
		with++
	}
	if with == 0 && len(wanted) == 0 {
		c.add(platform.StatusInfo, "vpn_nobody")
	}
	return nil
}
