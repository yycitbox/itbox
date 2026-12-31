package tools

import (
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

func TestVPN(t *testing.T) {
	state := &fakeplatform.State{VPN: fakeplatform.VPN{Available: true,
		Users: []fakeplatform.VPNUser{
			{Username: "sara", Name: "Sara Karimi", HasAccess: true, KeyExpiresAt: "2027-01-10T00:00:00Z"},
			{Username: "ali", Name: "Ali Rezaei"},
		},
		Devices: []fakeplatform.Device{
			{Name: "new-laptop", LastSeen: "2026-12-30T09:00:00Z"},
			{Name: "old-laptop", Groups: []fakeplatform.Group{{Name: "vpn-approved"}}},
		},
	}}
	got := facts(t, state, "vpn", nil)
	has(t, got, "Sara Karimi has VPN access", "2027-01-10", "new-laptop is waiting for approval")
	hasNot(t, got, "old-laptop", "Ali Rezaei")
	has(t, facts(t, state, "vpn", map[string]string{"person": "ali"}), "Ali Rezaei has no VPN access.")
	has(t, facts(t, state, "vpn", map[string]string{"person": "nobody"}), "No account matches nobody.")
	got = facts(t, &fakeplatform.State{}, "vpn", nil)
	has(t, got, "[unknown] The VPN or the directory is not installed")
	hasNot(t, got, "access")
}
