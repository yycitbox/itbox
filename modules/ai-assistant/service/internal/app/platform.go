package app

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"
)

// What the checkups look at, read from the platform's admin pages with the
// admin's own session. Only GET, and nothing secret is decoded.

type user struct {
	Username  string   `json:"username"`
	Name      string   `json:"name"`
	Groups    []string `json:"groups"`
	Disabled  bool     `json:"disabled"`
	Locked    bool     `json:"locked"`
	LastLogin string   `json:"last_login"`
}

type groupOff struct {
	Group  string `json:"group"`
	Module string `json:"module"`
}

type module struct {
	ID, Name, Status, Version, Latest string
}

type check struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type backupRun struct {
	Kind      string `json:"kind"`
	StartedAt string `json:"started_at"`
	Status    string `json:"status"`
	Error     string `json:"error_message"`
}

type logLine struct {
	At      string `json:"at"`
	Level   string `json:"level"`
	Source  string `json:"source"`
	Message string `json:"message"`
}

type platformUpdate struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
}

// The parts of a snapshot, each read on its own.
const (
	partUsers    = "users"
	partAccess   = "access"
	partModules  = "modules"
	partHealth   = "health"
	partSchedule = "backup_settings"
	partRuns     = "backup_history"
	partLog      = "log"
	partPlatform = "platform"
)

type snapshot struct {
	users                 []user
	noDirectory           bool
	off                   []groupOff
	governed              []string
	modules               []module // the whole catalog; not installed ones included
	checks                []check
	schedule, destination string
	runs                  []backupRun // newest first
	log                   []logLine   // warnings and errors, newest first
	platform              platformUpdate
	failed                map[string]bool // parts that couldn't be read
}

const readTimeout = 15 * time.Second

// read gathers the system. A part that can't be read is marked, not guessed.
func (a *App) read(ctx context.Context, r *http.Request) *snapshot {
	s := &snapshot{failed: map[string]bool{}}
	get := func(part, path string, into any) bool {
		ctx, cancel := context.WithTimeout(ctx, readTimeout)
		defer cancel()
		status, err := a.asPerson(r.WithContext(ctx), adminCookie, a.Platform+path, into)
		if err == nil && status != http.StatusOK {
			err = fmt.Errorf("answered %d", status)
		}
		if err != nil {
			log.Printf("read %s: %v", path, err)
			s.failed[part] = true
		}
		return err == nil
	}

	var users struct {
		Available bool   `json:"available"`
		Users     []user `json:"users"`
	}
	if get(partUsers, "/api/users", &users) {
		s.users, s.noDirectory = users.Users, !users.Available
	}

	var access struct {
		Modules []struct {
			ID string `json:"id"`
		} `json:"modules"`
		Off []groupOff `json:"off"`
	}
	if get(partAccess, "/api/access", &access) {
		s.off = access.Off
		for _, m := range access.Modules {
			s.governed = append(s.governed, m.ID)
		}
	}

	var modules struct {
		Catalog []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"catalog"`
		Statuses []struct {
			ModuleID string `json:"module_id"`
			Status   string `json:"status"`
		} `json:"statuses"`
		Updates map[string]struct {
			Latest string `json:"latest_version"`
		} `json:"updates"`
	}
	if get(partModules, "/api/modules", &modules) {
		status := map[string]string{}
		for _, st := range modules.Statuses {
			status[st.ModuleID] = st.Status
		}
		for _, m := range modules.Catalog {
			one := module{ID: m.ID, Name: m.Name, Version: m.Version, Status: status[m.ID], Latest: modules.Updates[m.ID].Latest}
			if one.Status == "" {
				one.Status = "not_installed"
			}
			s.modules = append(s.modules, one)
		}
	}

	var health struct {
		Checks []check `json:"checks"`
	}
	if get(partHealth, "/api/health/report", &health) {
		for _, c := range health.Checks {
			c.Detail = clean(c.Detail)
			s.checks = append(s.checks, c)
		}
	}

	// The settings also hold the storage passwords: these two fields only.
	var settings struct {
		Schedule    string `json:"schedule"`
		Destination string `json:"destination"`
	}
	if get(partSchedule, "/api/backup/config", &settings) {
		s.schedule, s.destination = settings.Schedule, settings.Destination
	}

	var history struct {
		Runs []backupRun `json:"runs"`
	}
	if get(partRuns, "/api/backup/history", &history) {
		for _, run := range history.Runs {
			run.Error = clean(run.Error)
			s.runs = append(s.runs, run)
		}
	}

	var entries struct {
		Entries []logLine `json:"entries"`
	}
	if get(partLog, "/api/system-log?level=warn&limit=100", &entries) {
		for _, e := range entries.Entries {
			e.Message = clean(e.Message)
			s.log = append(s.log, e)
		}
	}

	get(partPlatform, "/api/platform/update", &s.platform)
	return s
}
