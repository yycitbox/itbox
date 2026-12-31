package tools

import (
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

func TestBackups(t *testing.T) {
	state := &fakeplatform.State{Schedule: "daily", Destination: "aws", Runs: []fakeplatform.Run{
		{Kind: "backup", StartedAt: "2026-12-30T02:00:00Z", Status: "error", Error: "password=hunter2 refused"},
		{Kind: "restore", StartedAt: "2026-12-29T03:00:00Z", Status: "success"},
		{Kind: "backup", StartedAt: "2026-12-29T02:00:00Z", Status: "success"},
		{Kind: "backup", StartedAt: "2026-12-28T02:00:00Z", Status: "running"},
	}}
	got := facts(t, state, "backups", nil)
	has(t, got, "daily", "in AWS", "[problem] A backup failed (2026-12-30T02:00:00Z)", "refused",
		"[ok] A backup succeeded (2026-12-29T02:00:00Z).", "[unknown] A backup is running")
	hasNot(t, got, "hunter2", fakeplatform.StorageKey, "2026-12-29T03")
	got = facts(t, &fakeplatform.State{Schedule: "off", Destination: "local"}, "backups", nil)
	has(t, got, "[problem] Automatic backups are set to: off.", "on this server", "[problem] No backup has ever run.")
}
