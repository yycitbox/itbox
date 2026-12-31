package app

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"sync"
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
	Server                            string // a second server's name; empty on the main one
	Offline                           bool   // that server doesn't answer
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

const (
	readTimeout = 15 * time.Second
	// The health report asks each module in turn, and a dead second server
	// makes every one of its modules wait.
	healthTimeout = 45 * time.Second
	// The log is kept for months; "what went wrong" means lately.
	logDays = 7
)

// read gathers the system, all parts at once. A part that can't be read is
// marked, not guessed.
func (a *App) read(ctx context.Context, r *http.Request) *snapshot {
	s := &snapshot{failed: map[string]bool{}}
	var mu sync.Mutex
	var reads sync.WaitGroup
	// get reads one page and, if that worked, keeps what was in it.
	get := func(part, path string, limit time.Duration, into any, keep func()) {
		reads.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, limit)
			defer cancel()
			status, err := a.asPerson(r.Clone(ctx), adminCookie, a.Platform+path, into)
			if err == nil && status != http.StatusOK {
				err = fmt.Errorf("answered %d", status)
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				log.Printf("read %s: %v", path, err)
				s.failed[part] = true
				return
			}
			keep()
		})
	}

	var users struct {
		Available bool   `json:"available"`
		Users     []user `json:"users"`
	}
	get(partUsers, "/api/users", readTimeout, &users, func() {
		s.users, s.noDirectory = users.Users, !users.Available
	})

	var access struct {
		Modules []struct {
			ID string `json:"id"`
		} `json:"modules"`
		Off []groupOff `json:"off"`
	}
	get(partAccess, "/api/access", readTimeout, &access, func() {
		s.off = access.Off
		for _, m := range access.Modules {
			s.governed = append(s.governed, m.ID)
		}
	})

	var modules struct {
		Catalog []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"catalog"`
		Statuses []struct {
			ModuleID string `json:"module_id"`
			Status   string `json:"status"`
			Server   string `json:"server"`
			Offline  bool   `json:"server_offline"`
		} `json:"statuses"`
		Updates map[string]struct {
			Latest string `json:"latest_version"`
		} `json:"updates"`
	}
	get(partModules, "/api/modules", healthTimeout, &modules, func() {
		for _, m := range modules.Catalog {
			one := module{ID: m.ID, Name: m.Name, Version: m.Version, Status: "not_installed", Latest: modules.Updates[m.ID].Latest}
			for _, st := range modules.Statuses {
				if st.ModuleID == m.ID {
					one.Status, one.Server, one.Offline = st.Status, st.Server, st.Offline
				}
			}
			s.modules = append(s.modules, one)
		}
	})

	var health struct {
		Checks []check `json:"checks"`
	}
	get(partHealth, "/api/health/report", healthTimeout, &health, func() {
		for _, c := range health.Checks {
			c.Detail = clean(c.Detail)
			s.checks = append(s.checks, c)
		}
	})

	// The settings also hold the storage passwords: these two fields only.
	var settings struct {
		Schedule    string `json:"schedule"`
		Destination string `json:"destination"`
	}
	get(partSchedule, "/api/backup/config", readTimeout, &settings, func() {
		s.schedule, s.destination = settings.Schedule, settings.Destination
	})

	var history struct {
		Runs []backupRun `json:"runs"`
	}
	get(partRuns, "/api/backup/history", readTimeout, &history, func() {
		for _, run := range history.Runs {
			run.Error = clean(run.Error)
			s.runs = append(s.runs, run)
		}
	})

	var entries struct {
		Entries []logLine `json:"entries"`
	}
	since := time.Now().AddDate(0, 0, -logDays).Format(time.DateOnly)
	get(partLog, "/api/system-log?level=warn&limit=100&from="+since, readTimeout, &entries, func() {
		for _, e := range entries.Entries {
			e.Message = clean(e.Message)
			s.log = append(s.log, e)
		}
	})

	var update platformUpdate
	get(partPlatform, "/api/platform/update", readTimeout, &update, func() { s.platform = update })

	reads.Wait()
	return s
}
