package tools

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"it-platform/ai/internal/fakeplatform"
	"it-platform/ai/internal/platform"
)

// The model says "VPN"; the manifest says "VPN (Netbird)".
func TestRealFeatureNames(t *testing.T) {
	state := &fakeplatform.State{}
	manifests, _ := filepath.Glob("../../../../*/manifest.yaml")
	name := regexp.MustCompile(`(?m)^name: (.+)$`)
	for _, m := range manifests {
		text, err := os.ReadFile(m)
		if err != nil {
			t.Fatal(err)
		}
		state.Modules = append(state.Modules, fakeplatform.Module{ID: filepath.Base(filepath.Dir(m)), Name: name.FindStringSubmatch(string(text))[1], Status: "stopped"})
	}
	for said, want := range map[string]string{
		"File Share": "File Share (WebDAV) is", "webdav": "File Share (WebDAV) is", "VPN": "VPN (Netbird) is",
		"LDAP": "Identity (OpenLDAP) is", "Identity": "Identity (OpenLDAP) is", "phone": "Phone System is",
		"backup storage": "Backup Storage (Garage) is", "Office": "Office is", "video calls": "Video Calls is",
		"calendar": "Calendar is",
	} {
		has(t, facts(t, state, "features", map[string]string{"feature": said}), want)
	}
	// Words that fit two features pick neither.
	has(t, facts(t, state, "features", map[string]string{"feature": "radicale"}), "OfficeMarmot has no feature named radicale")
}

func changes() *fakeplatform.State {
	return &fakeplatform.State{
		Users:   []fakeplatform.User{{Username: "sara.k", Name: "Sara Ahmadi"}},
		Modules: []fakeplatform.Module{{ID: "fileshare-webdav", Name: "File Share (WebDAV)", Status: "running"}},
		Audit: []fakeplatform.AuditEntry{
			{At: "2026-12-30T10:00:00Z", Actor: "evil@x.test", ActorKind: "admin", Action: "login-failed", Status: 401},
			{At: "2026-12-30T09:30:00Z", Actor: "evil@x.test", ActorKind: "admin", Action: "login-blocked", Status: 429},
			{At: "2026-12-30T09:00:00Z", Actor: "boss@corp.test", ActorKind: "admin", Action: "disable-user", Target: "ben", Status: 200},
			{At: "2026-12-30T08:00:00Z", Actor: "sara.k", ActorKind: "employee", Action: "portal-upload", Status: 200},
			{At: "2026-12-30T07:00:00Z", Actor: "boss@corp.test", ActorKind: "admin", Action: "disable-module", Target: "fileshare-webdav", Status: 500},
		},
	}
}

func TestWhoChangedByWhatPeopleSay(t *testing.T) {
	ask := func(args map[string]string) string { return facts(t, changes(), "who_changed", args) }
	has(t, ask(map[string]string{"about": "File Share"}), "disable-module fileshare-webdav")
	has(t, ask(map[string]string{"about": "disable user"}), "disable-user ben")
	has(t, ask(map[string]string{"person": "Sara Ahmadi"}), "portal-upload")
	has(t, ask(map[string]string{"person": "boss@corp.test"}), "disable-user ben")
	has(t, ask(map[string]string{"about": "printer"}), "No matching changes", "printer", "7 days")

	all := ask(nil)
	has(t, all, "someone failed to sign in as an administrator", "was blocked from signing in as an administrator",
		"disable-module fileshare-webdav and it failed")
	hasNot(t, all, "the administrator tried login", "evil", "was refused")
	hasNot(t, ask(map[string]string{"person": "administrator"}), "sign in as")
}

func TestLogsSayHowMuchWasSearched(t *testing.T) {
	state := &fakeplatform.State{}
	has(t, facts(t, state, "search_log", nil), "No matching log lines (warnings and errors only, last 7 days).")
	has(t, facts(t, state, "search_log", map[string]string{"level": "all", "days": "30"}), "(every level, last 30 days)")
	for range 150 {
		state.Log = append(state.Log, fakeplatform.Event{Level: "error", Source: "x", Message: "boom"})
	}
	has(t, facts(t, state, "search_log", nil), "Only the newest 100 of 150 matching log lines were looked at.")
	logs := &fakeplatform.State{ModuleLogs: map[string]string{"platform": "fine\n"}}
	has(t, facts(t, logs, "module_log", map[string]string{"feature": "platform", "contains": "zzz"}), "No matching log lines (the last 200 lines).")
}

func TestVPNKeysAndDevices(t *testing.T) {
	state := &fakeplatform.State{VPN: fakeplatform.VPN{Available: true,
		Users: []fakeplatform.VPNUser{
			{Username: "sara", Name: "Sara Karimi", HasAccess: true, KeyExpiresAt: "2020-01-10T00:00:00Z"},
			{Username: "ali", Name: "Ali Rezaei", HasAccess: true, KeyExpiresAt: "2099-01-10T00:00:00Z"},
		},
		Devices: []fakeplatform.Device{
			{Name: "saras-phone", Groups: []fakeplatform.Group{{Name: "user-sara"}}},
			{Name: "alis-laptop", Groups: []fakeplatform.Group{{Name: "user-ali"}}},
		},
	}}
	got := facts(t, state, "vpn", nil)
	has(t, got, "Sara Karimi has VPN access", "expired on 2020-01-10", "devices already added keep working",
		"only adds a new device and expires 2099-01-10", "Device saras-phone of Sara Karimi is waiting")
	got = facts(t, state, "vpn", map[string]string{"person": "ali"})
	has(t, got, "alis-laptop")
	hasNot(t, got, "saras-phone")
}

func TestBackupsOverdueOrBlocked(t *testing.T) {
	state := &fakeplatform.State{Schedule: "daily", Destination: "local",
		Runs:   []fakeplatform.Run{{Kind: "backup", StartedAt: "2026-10-01T02:00:00Z", Status: "success"}},
		Checks: []fakeplatform.Check{{Name: "Backup", Status: "bad", Detail: "Last backup 90 days ago — overdue"}},
	}
	got := facts(t, state, "backups", nil)
	has(t, got, "[problem] Backup has a problem: Last backup 90 days ago", "[info] Automatic backups are set to: daily.")
	state.Checks = nil
	state.Fail = map[string]int{"/api/health/report": 500}
	has(t, facts(t, state, "backups", nil), "[unknown] Could not be read: health report.")
}

func TestAccessPicksTheExactAccount(t *testing.T) {
	state := office()
	state.Users = []fakeplatform.User{
		{Username: "sara", Name: "Sara"}, {Username: "sara.k", Name: "Sara Karimi"},
		{Username: "ali1", Name: "Ali Rezaei"}, {Username: "ali2", Name: "Ali Rezaei"},
	}
	ask := func(person string) string {
		return facts(t, state, "access", map[string]string{"person": person, "feature": "wiki"})
	}
	has(t, ask("sara"), "Sara may use Wiki.")
	has(t, ask("Sara Karimi"), "Sara Karimi may use Wiki.")
	has(t, ask("Ali Rezaei"), "Ali Rezaei (ali1), Ali Rezaei (ali2)")
	has(t, ask("ali2"), "Ali Rezaei may use Wiki.")
}

func TestGuideForRealQuestions(t *testing.T) {
	for question, want := range map[string]string{
		"cannot sign in": "Users and access", "user cannot log in": "Users and access", "locked account": "Users and access",
		"forgot password": "Users and access", "network drive": "File Share (WebDAV)", "certificate expired": "HTTPS",
		"alerts": "Health and alerts", "wiki will not start": "Wiki", "phone has no audio": "Phone System",
		"backup failed": "Backup", "remote access": "VPN (Netbird)", "disk is full": "Health and alerts",
	} {
		got := facts(t, &fakeplatform.State{}, "guide", map[string]string{"topic": question})
		has(t, got, "OfficeMarmot notes, "+want+": What it does")
	}
}

// What the platform could not check is not a fault, and not fine either.
func TestHealthCouldNotCheck(t *testing.T) {
	got := facts(t, &fakeplatform.State{Checks: []fakeplatform.Check{{Name: "Wiki", Status: "warn", Detail: "Couldn't check: docker"}}}, "health", nil)
	has(t, got, "[unknown] Wiki could not be checked")
	hasNot(t, got, "has a problem", "passed")
	got = facts(t, &fakeplatform.State{Checks: []fakeplatform.Check{{Name: "Wiki", Status: "ok"}}}, "health", nil)
	has(t, got, "switched off are not checked")
}

// The words searched for can be the question's words: they stay out of the log.
func TestFailedReadLogsNoWords(t *testing.T) {
	var written bytes.Buffer
	log.SetOutput(&written)
	defer log.SetOutput(os.Stderr)
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	r := httptest.NewRequest("POST", "/", nil)
	r.AddCookie(&http.Cookie{Name: "itp_session", Value: "x"})
	if _, err := Run(t.Context(), platform.NewSession(r, server.URL), "search_log", map[string]string{"words": "salary"}); err != nil {
		t.Fatal(err)
	}
	if written.Len() == 0 || bytes.Contains(written.Bytes(), []byte("salary")) {
		t.Errorf("logged: %s", written.String())
	}
}
