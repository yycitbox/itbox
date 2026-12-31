package tools

import (
	"context"
	"slices"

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
	// Waiting devices first: they are what needs doing.
	for _, d := range page.Devices {
		approved := slices.ContainsFunc(d.Groups, func(g struct {
			Name string `json:"name"`
		}) bool {
			return g.Name == approvedGroup
		})
		if !approved {
			c.add(platform.StatusProblem, "device_waiting", "device", d.Name, "when", d.LastSeen)
		}
	}
	wanted := map[string]bool{}
	if person := c.args["person"]; person != "" {
		var users []platform.User
		for _, u := range page.Users {
			users = append(users, platform.User{Username: u.Username, Name: u.Name})
		}
		for _, u := range matching(users, person) {
			wanted[u.Username] = true
		}
		if len(wanted) == 0 {
			c.add(platform.StatusUnknown, "no_account", "name", person)
			return nil
		}
	}
	with := 0
	for _, u := range page.Users {
		if len(wanted) > 0 && !wanted[u.Username] {
			continue
		}
		who := name(platform.User{Username: u.Username, Name: u.Name})
		switch {
		case u.HasAccess && u.KeyExpiresAt != "":
			c.add(platform.StatusInfo, "vpn_access_until", "person", who, "until", u.KeyExpiresAt)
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
