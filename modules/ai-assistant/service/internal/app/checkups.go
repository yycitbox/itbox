package app

import (
	"slices"
	"strconv"
	"strings"
)

// The checkups. The model only chooses one and the names it is about; what is
// right or wrong is decided here. A part that couldn't be read gives an
// "unknown" finding, never an "ok" one.

type Finding struct {
	Status string            `json:"status"` // ok, problem, unknown, info
	Code   string            `json:"code"`
	Params map[string]string `json:"params,omitempty"`
	Fix    string            `json:"fix,omitempty"` // a code too
}

const (
	statusOK      = "ok"
	statusProblem = "problem"
	statusUnknown = "unknown"
	statusInfo    = "info" // a record of something past, not a fault now
)

var checkupIDs = []string{"sign_in", "cannot_use", "person_access", "who_can", "not_working", "health", "backup", "resources", "errors", "updates"}

const (
	directoryModule = "ldap-openldap"
	maxNames        = 30
	maxModuleLines  = 5
	maxErrorLines   = 10
)

// sentences say each finding in English, for the model. The pages have their
// own wording in each language under the same codes.
var sentences = map[string]string{
	"account_exists":             "{person} has an account.",
	"disabled":                   "The account of {person} is disabled.",
	"not_disabled":               "The account of {person} is not disabled.",
	"locked":                     "The account of {person} is locked after too many wrong passwords.",
	"not_locked":                 "The account of {person} is not locked.",
	"last_sign_in":               "{person} last signed in on {when}.",
	"never_signed_in":            "{person} has never signed in to the portal.",
	"directory_running":          "The directory that holds the accounts is {status}.",
	"access_allowed":             "{person} is allowed to use {module}.",
	"access_refused":             "{person} may not use {module}: none of their groups ({groups}) allows it.",
	"access_not_by_group":        "Access to {module} is not controlled by groups, so this does not show who has it.",
	"module_state":               "{module} is {status}.",
	"not_installed":              "{module} is not installed.",
	"folder_rules_not_checked":   "Permissions on single folders were not checked.",
	"page_rules_not_checked":     "Permissions on single wiki pages were not checked.",
	"people_allowed":             "People who may use {module} ({count}): {names}.",
	"people_refused":             "People who may not use {module} ({count}): {names}.",
	"health_check":               "{name}: {detail}.",
	"log_line":                   "System log, {at}, {source}: {message}",
	"all_ok":                     "Every health check passed.",
	"schedule":                   "Automatic backups are set to: {schedule}.",
	"destination":                "Backups are kept: {destination}.",
	"backup_ok":                  "The last backup succeeded ({at}).",
	"backup_failed":              "The last backup failed ({at}): {error}",
	"backup_running":             "A backup is running now (started {at}).",
	"never_ran":                  "No backup has ever run.",
	"no_errors":                  "The system log has no warnings or errors in the last 7 days.",
	"platform_update":            "ITBox {latest} is available; this server has {current}.",
	"platform_current":           "ITBox is up to date ({current}).",
	"module_update":              "{module} has a newer version, {latest}.",
	"modules_current":            "No newer module version is known, but the last update check may not have run.",
	"server_unreachable":         "{module} runs on the second server {server}, which does not answer.",
	"main_server_only":           "Only the main server's disk and memory were checked, not the second servers.",
	"users_unreadable":           "The list of users could not be read.",
	"access_unreadable":          "The access rules could not be read.",
	"modules_unreadable":         "The list of modules could not be read.",
	"health_unreadable":          "The health checks could not be read.",
	"backup_settings_unreadable": "The backup settings could not be read.",
	"backup_history_unreadable":  "The backup history could not be read.",
	"log_unreadable":             "The system log could not be read.",
	"platform_unreadable":        "Whether a newer ITBox exists could not be read.",
}

var places = map[string]string{"local": "on this server", "aws": "in AWS", "sftp": "on an SFTP server"}

var fixes = map[string]string{
	"enable_user":            "Enable the account under Users.",
	"wait_or_reset_password": "Wait five minutes, or reset the password under Users.",
	"allow_under_access":     "Allow it under Access, or add the person to a group that has it.",
	"start_module":           "Start it, or look at its log, in the Module Store.",
	"install_module":         "Install it from the Module Store.",
	"run_backup":             "Turn on automatic backups or run one on the Backup page.",
	"free_disk":              "Free some disk space or add more.",
	"update":                 "Update it under Settings or in the Module Store.",
	"check_server":           "Check that the second server is switched on and connected.",
}

var findingCodes = []string{
	"account_exists", "disabled", "not_disabled", "locked", "not_locked", "last_sign_in", "never_signed_in", "directory_running",
	"access_allowed", "access_refused", "access_not_by_group", "module_state", "not_installed", "folder_rules_not_checked",
	"page_rules_not_checked", "people_allowed", "people_refused", "health_check", "log_line", "all_ok", "schedule", "destination",
	"backup_ok", "backup_failed", "backup_running", "never_ran", "no_errors", "platform_update", "platform_current",
	"module_update", "modules_current", "server_unreachable", "main_server_only", "users_unreadable", "access_unreadable", "modules_unreadable", "health_unreadable",
	"backup_settings_unreadable", "backup_history_unreadable", "log_unreadable", "platform_unreadable",
}

func english(f Finding) string {
	s := sentences[f.Code]
	if f.Code == "health_check" && f.Status != statusOK {
		s = "{name} has a problem: {detail}."
	}
	if s == "" {
		return f.Code
	}
	for k, v := range f.Params {
		if k == "destination" {
			v = places[v]
		}
		s = strings.ReplaceAll(s, "{"+k+"}", v)
	}
	if fix := fixes[f.Fix]; fix != "" {
		s += " Fix: " + fix
	}
	return s
}

// findings collects what a checkup found.
type findings []Finding

// add takes params as name, value pairs.
func (f *findings) add(status, code, fix string, params ...string) {
	one := Finding{Status: status, Code: code, Fix: fix}
	for i := 0; i+1 < len(params); i += 2 {
		if one.Params == nil {
			one.Params = map[string]string{}
		}
		one.Params[params[i]] = params[i+1]
	}
	*f = append(*f, one)
}

// readable reports whether a part was read, and says so if not.
func (f *findings) readable(s *snapshot, part string) bool {
	if s.failed[part] {
		f.add(statusUnknown, part+"_unreadable", "")
		return false
	}
	return true
}

func (s *snapshot) person(username string) (user, bool) {
	i := slices.IndexFunc(s.users, func(u user) bool { return u.Username == username })
	if i < 0 {
		return user{}, false
	}
	return s.users[i], true
}

func (s *snapshot) module(id string) (module, bool) {
	i := slices.IndexFunc(s.modules, func(m module) bool { return m.ID == id })
	if i < 0 {
		return module{ID: id, Name: id}, false
	}
	return s.modules[i], true
}

func name(u user) string {
	if u.Name != "" {
		return u.Name
	}
	return u.Username
}

// allowed is the platform's own rule (see its access package): refused only
// when every group the person is in has the module off.
func (s *snapshot) allowed(u user, moduleID string) bool {
	return len(u.Groups) == 0 || slices.ContainsFunc(u.Groups, func(g string) bool {
		return !slices.Contains(s.off, groupOff{Group: g, Module: moduleID})
	})
}

func (f *findings) access(s *snapshot, u user, m module) {
	switch {
	case !slices.Contains(s.governed, m.ID):
		f.add(statusUnknown, "access_not_by_group", "", "module", m.Name)
	case s.allowed(u, m.ID):
		f.add(statusOK, "access_allowed", "", "person", name(u), "module", m.Name)
	default:
		f.add(statusProblem, "access_refused", "allow_under_access", "person", name(u), "module", m.Name, "groups", strings.Join(u.Groups, ", "))
	}
}

func (f *findings) state(m module) {
	switch {
	case m.Offline:
		f.add(statusProblem, "server_unreachable", "check_server", "module", m.Name, "server", m.Server)
		return
	}
	switch m.Status {
	case "running":
		f.add(statusOK, "module_state", "", "module", m.Name, "status", m.Status)
	case "not_installed":
		f.add(statusProblem, "not_installed", "install_module", "module", m.Name)
	default:
		f.add(statusProblem, "module_state", "start_module", "module", m.Name, "status", m.Status)
	}
}

// check adds one of the platform's health checks.
func (f *findings) check(c check) {
	status, fix := statusOK, ""
	if c.Status != "ok" {
		status = statusProblem
		if c.Name == "Disk space" {
			fix = "free_disk"
		}
	}
	f.add(status, "health_check", fix, "name", c.Name, "detail", c.Detail)
}

func (f *findings) line(status string, l logLine) {
	f.add(status, "log_line", "", "at", l.At, "source", l.Source, "message", cut(l.Message, 300))
}

func run(checkup string, s *snapshot, person, moduleID string) []Finding {
	f := findings{}
	switch checkup {
	case "sign_in":
		f.signIn(s, person)
	case "cannot_use":
		f.cannotUse(s, person, moduleID)
	case "person_access":
		f.personAccess(s, person)
	case "who_can":
		f.whoCan(s, moduleID)
	case "not_working":
		f.notWorking(s, moduleID)
	case "health":
		f.health(s)
	case "backup":
		f.backup(s)
	case "resources":
		if f.readable(s, partHealth) {
			for _, c := range s.checks {
				if c.Name == "Disk space" || c.Name == "Memory" {
					f.check(c)
				}
			}
			if slices.ContainsFunc(s.modules, func(m module) bool { return m.Server != "" }) {
				f.add(statusUnknown, "main_server_only", "")
			}
		}
	case "errors":
		f.errors(s)
	case "updates":
		f.updates(s)
	}
	return f
}

func (f *findings) signIn(s *snapshot, person string) {
	if !f.users(s) {
		return
	}
	u, ok := s.person(person)
	if !ok {
		return
	}
	who := []string{"person", name(u)}
	f.add(statusOK, "account_exists", "", who...)
	if u.Disabled {
		f.add(statusProblem, "disabled", "enable_user", who...)
	} else {
		f.add(statusOK, "not_disabled", "", who...)
	}
	if u.Locked {
		f.add(statusProblem, "locked", "wait_or_reset_password", who...)
	} else {
		f.add(statusOK, "not_locked", "", who...)
	}
	if u.LastLogin != "" {
		f.add(statusOK, "last_sign_in", "", "person", name(u), "when", u.LastLogin)
	} else {
		f.add(statusOK, "never_signed_in", "", who...)
	}
	f.directory(s)
}

func (f *findings) directory(s *snapshot) {
	if !f.readable(s, partModules) {
		return
	}
	if m, _ := s.module(directoryModule); m.Status == "running" {
		f.add(statusOK, "directory_running", "", "status", m.Status)
	} else {
		f.add(statusProblem, "directory_running", "start_module", "status", m.Status)
	}
}

// users reports whether the accounts were read. If not, it says so, and says
// how the directory is: that is usually why.
func (f *findings) users(s *snapshot) bool {
	if !s.failed[partUsers] && !s.noDirectory {
		return true
	}
	f.add(statusUnknown, "users_unreadable", "")
	f.directory(s)
	return false
}

// account adds what stops a person whatever the feature.
func (f *findings) account(s *snapshot, person string) (user, bool) {
	if !f.users(s) {
		return user{}, false
	}
	u, ok := s.person(person)
	if !ok {
		return u, false
	}
	if u.Disabled {
		f.add(statusProblem, "disabled", "enable_user", "person", name(u))
	} else {
		f.add(statusOK, "not_disabled", "", "person", name(u))
	}
	if u.Locked {
		f.add(statusProblem, "locked", "wait_or_reset_password", "person", name(u))
	}
	return u, true
}

func (f *findings) cannotUse(s *snapshot, person, moduleID string) {
	u, ok := f.account(s, person)
	m, _ := s.module(moduleID)
	// There are no access rules for what isn't installed.
	if ok && m.Status != "not_installed" && f.readable(s, partAccess) {
		f.access(s, u, m)
	}
	if f.readable(s, partModules) {
		f.state(m)
	}
	switch moduleID {
	case "fileshare-webdav":
		f.add(statusUnknown, "folder_rules_not_checked", "")
	case "wiki":
		f.add(statusUnknown, "page_rules_not_checked", "")
	}
}

func (f *findings) personAccess(s *snapshot, person string) {
	u, ok := f.account(s, person)
	// The account line is about one feature; here only trouble is worth it.
	*f = slices.DeleteFunc(*f, func(one Finding) bool { return one.Code == "not_disabled" })
	if !ok || !f.readable(s, partAccess) || !f.readable(s, partModules) {
		return
	}
	for _, m := range s.modules {
		if m.Status != "not_installed" && slices.Contains(s.governed, m.ID) {
			f.access(s, u, m)
		}
	}
}

func (f *findings) whoCan(s *snapshot, moduleID string) {
	if !f.readable(s, partAccess) {
		return
	}
	m, _ := s.module(moduleID)
	if m.Status == "not_installed" {
		f.state(m)
		return
	}
	if !slices.Contains(s.governed, moduleID) {
		f.add(statusUnknown, "access_not_by_group", "", "module", m.Name)
		return
	}
	if !f.users(s) {
		return
	}
	var yes, no []string
	for _, u := range s.users {
		if !u.Disabled && s.allowed(u, moduleID) {
			yes = append(yes, name(u))
		} else {
			no = append(no, name(u))
		}
	}
	list := func(code string, names []string) {
		if len(names) == 0 {
			return
		}
		shown := strings.Join(names[:min(len(names), maxNames)], ", ")
		if len(names) > maxNames {
			shown += ", …"
		}
		f.add(statusOK, code, "", "module", m.Name, "count", strconv.Itoa(len(names)), "names", shown)
	}
	list("people_allowed", yes)
	list("people_refused", no)
}

func (f *findings) notWorking(s *snapshot, moduleID string) {
	if !f.readable(s, partModules) {
		return
	}
	m, _ := s.module(moduleID)
	f.state(m)
	if m.Status == "not_installed" {
		return
	}
	if f.readable(s, partHealth) {
		for _, c := range s.checks {
			if c.Name == m.Name {
				f.check(c)
			}
		}
	}
	if f.readable(s, partLog) {
		// While it runs, what it logged is history.
		status := statusInfo
		if m.Status != "running" {
			status = statusProblem
		}
		n := 0
		for _, l := range s.log {
			// The platform writes a module's crashes under its own name.
			own := l.Source == moduleID || l.Source == "platform" && strings.HasPrefix(l.Message, m.Name+":")
			if own && n < maxModuleLines {
				f.line(status, l)
				n++
			}
		}
	}
}

func (f *findings) health(s *snapshot) {
	healthRead := f.readable(s, partHealth)
	if healthRead {
		for _, c := range s.checks {
			if c.Status != "ok" {
				f.check(c)
			}
		}
	}
	// The health checks leave out what an admin stopped.
	modulesRead := f.readable(s, partModules)
	for _, m := range s.modules {
		checked := slices.ContainsFunc(s.checks, func(c check) bool { return c.Name == m.Name && c.Status != "ok" })
		if m.Status != "running" && m.Status != "not_installed" && !checked {
			f.state(m)
		}
	}
	if healthRead && modulesRead && len(*f) == 0 {
		f.add(statusOK, "all_ok", "")
	}
}

func (f *findings) backup(s *snapshot) {
	if f.readable(s, partSchedule) {
		if s.schedule == "off" {
			f.add(statusProblem, "schedule", "run_backup", "schedule", s.schedule)
		} else {
			f.add(statusOK, "schedule", "", "schedule", s.schedule)
		}
		f.add(statusOK, "destination", "", "destination", s.destination)
	}
	if f.readable(s, partRuns) {
		i := slices.IndexFunc(s.runs, func(r backupRun) bool { return r.Kind == "backup" })
		switch {
		case i < 0:
			f.add(statusProblem, "never_ran", "run_backup")
		case s.runs[i].Status == "error":
			f.add(statusProblem, "backup_failed", "run_backup", "at", s.runs[i].StartedAt, "error", cut(s.runs[i].Error, 300))
		case s.runs[i].Status == "running":
			f.add(statusUnknown, "backup_running", "", "at", s.runs[i].StartedAt)
		default:
			f.add(statusOK, "backup_ok", "", "at", s.runs[i].StartedAt)
		}
	}
	if f.readable(s, partHealth) {
		for _, c := range s.checks {
			if c.Name == "Backup" {
				f.check(c)
			}
		}
	}
}

func (f *findings) errors(s *snapshot) {
	if !f.readable(s, partLog) {
		return
	}
	for _, l := range s.log[:min(len(s.log), maxErrorLines)] {
		f.line(statusInfo, l)
	}
	if len(s.log) == 0 {
		f.add(statusOK, "no_errors", "")
	}
}

func (f *findings) updates(s *snapshot) {
	if f.readable(s, partPlatform) {
		if s.platform.Latest == "" { // the release check got no answer
			f.add(statusUnknown, "platform_unreadable", "")
		} else if s.platform.Available {
			f.add(statusProblem, "platform_update", "update", "current", s.platform.Current, "latest", s.platform.Latest)
		} else {
			f.add(statusOK, "platform_current", "", "current", s.platform.Current)
		}
	}
	if !f.readable(s, partModules) {
		return
	}
	newer := 0
	for _, m := range s.modules {
		if m.Latest != "" && m.Status != "not_installed" {
			f.add(statusProblem, "module_update", "update", "module", m.Name, "latest", m.Latest)
			newer++
		}
	}
	if newer == 0 && !s.failed[partPlatform] {
		f.add(statusUnknown, "modules_current", "")
	}
}
