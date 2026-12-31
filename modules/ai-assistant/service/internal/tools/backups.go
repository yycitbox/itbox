package tools

import (
	"context"

	"it-platform/ai/internal/platform"
)

const maxRuns = 5

var backups = Tool{
	Name: "backups", Role: platform.Admin, run: runBackups,
	About: "the backup schedule, where backups are kept, and the last runs",
}

var places = map[string]string{"local": "on this server", "aws": "in AWS", "sftp": "on an SFTP server"}

func runBackups(ctx context.Context, c *call) error {
	// The platform already judges whether the backups are too old, or blocked
	// until the backup key is saved.
	var report struct {
		Checks []platform.Check `json:"checks"`
	}
	if c.read(ctx, "health report", "/api/health/report", &report) {
		for _, check := range report.Checks {
			if check.Name == "Backup" {
				c.healthCheck(check)
			}
		}
	}
	// The settings also hold the storage passwords: these two fields only.
	var settings struct {
		Schedule    string `json:"schedule"`
		Destination string `json:"destination"`
	}
	if c.read(ctx, "backup settings", "/api/backup/config", &settings) {
		status := platform.StatusInfo
		if settings.Schedule == "off" {
			status = platform.StatusProblem
		}
		c.add(status, "schedule", "schedule", settings.Schedule)
		place := places[settings.Destination]
		if place == "" {
			place = settings.Destination
		}
		c.add(platform.StatusInfo, "destination", "destination", place)
	}
	var history struct {
		Runs []platform.BackupRun `json:"runs"` // newest first
	}
	if !c.read(ctx, "backup history", "/api/backup/history", &history) {
		return nil
	}
	shown := 0
	for _, r := range history.Runs {
		if r.Kind != "backup" || shown == maxRuns {
			continue
		}
		shown++
		switch r.Status {
		case "error":
			c.add(platform.StatusProblem, "backup_failed", "at", r.StartedAt, "error", logText(r.Error))
		case "running":
			c.add(platform.StatusUnknown, "backup_running", "at", r.StartedAt)
		default:
			c.add(platform.StatusOK, "backup_ok", "at", r.StartedAt)
		}
	}
	if shown == 0 {
		c.add(platform.StatusProblem, "never_ran")
	}
	return nil
}
