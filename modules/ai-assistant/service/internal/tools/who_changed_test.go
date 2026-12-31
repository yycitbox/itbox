package tools

import (
	"strings"
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

func TestWhoChanged(t *testing.T) {
	state := &fakeplatform.State{Audit: []fakeplatform.AuditEntry{
		{At: "2026-12-30T09:00:00Z", Actor: "boss@corp.test", ActorKind: "admin", Action: "disable-user", Target: "ben", Status: 200},
		{At: "2026-12-30T08:00:00Z", Actor: "sara.k", ActorKind: "employee", Action: "delete-user", Target: "ali", Status: 403},
		{At: "2026-12-30T07:00:00Z", Actor: "boss@corp.test", ActorKind: "admin", Action: "install-module", Target: "wiki", Status: 200},
	}}
	got := facts(t, state, "who_changed", map[string]string{"about": "Ben"})
	has(t, got, "the administrator", "disable-user", "ben")
	hasNot(t, got, "install-module", "boss@corp.test")
	all := facts(t, state, "who_changed", nil)
	has(t, all, "sara.k", "was refused", "delete-user", "install-module")
	hasNot(t, all, "boss", "Only the newest")
	hasNot(t, facts(t, state, "who_changed", map[string]string{"person": "SARA"}), "install-module")
	has(t, facts(t, state, "who_changed", map[string]string{"about": "zzz"}), "No matching changes")
}

// With more history than one page, finding nothing proves nothing.
func TestWhoChangedSaysWhenNotAllWasRead(t *testing.T) {
	state := &fakeplatform.State{}
	for range 250 {
		state.Audit = append(state.Audit, fakeplatform.AuditEntry{Actor: "x", Action: "sign-in", Status: 200})
	}
	got := facts(t, state, "who_changed", map[string]string{"about": "zzz"})
	has(t, got, "Only the newest 200 of 250")
	if !strings.Contains(strings.Join(state.Seen, " "), "limit=200") {
		t.Errorf("seen %v", state.Seen)
	}
}

// Signing in changes nothing: a day of it would crowd out what did change.
func TestWhoChangedLeavesOutSignIns(t *testing.T) {
	state := &fakeplatform.State{Audit: []fakeplatform.AuditEntry{
		{At: "2026-12-30T09:00:00Z", Actor: "boss@corp.test", ActorKind: "admin", Action: "login", Status: 200},
		{At: "2026-12-30T08:30:00Z", Actor: "sara.k", ActorKind: "employee", Action: "portal-login", Status: 200},
		{At: "2026-12-30T08:00:00Z", Actor: "boss@corp.test", ActorKind: "admin", Action: "disable-module", Target: "wiki", Status: 200},
	}}
	got := facts(t, state, "who_changed", nil)
	has(t, got, "disable-module")
	hasNot(t, got, "did login", "portal-login")
	for _, about := range []string{"login", "sign in"} {
		has(t, facts(t, state, "who_changed", map[string]string{"about": about}), "did login", "portal-login")
	}
}

// Reading a feature's log is recorded too. It changes nothing, and the
// assistant's own reading must not crowd out the changes.
func TestWhoChangedLeavesOutLogReading(t *testing.T) {
	state := &fakeplatform.State{Audit: []fakeplatform.AuditEntry{
		{At: "2026-12-30T09:00:00.881673Z", Actor: "x", Action: "module-logs", Target: "wiki", Status: 200},
		{At: "2026-12-30T08:00:00.5Z", Actor: "x", Action: "enable-module", Status: 200},
	}}
	got := facts(t, state, "who_changed", nil)
	has(t, got, "2026-12-30T08:00:00Z: x did enable-module.")
	hasNot(t, got, "module-logs")
}

// Asked about signing in, the failures are what matter most, and a name still
// narrows them.
func TestWhoChangedSignInsKeepFailuresAndFilters(t *testing.T) {
	state := &fakeplatform.State{Audit: []fakeplatform.AuditEntry{
		{At: "2026-12-30T09:00:00Z", Actor: "x@y.test", ActorKind: "admin", Action: "login-failed", Status: 401},
		{At: "2026-12-30T08:30:00Z", Actor: "sara.k", ActorKind: "employee", Action: "portal-login", Status: 200},
		{At: "2026-12-30T08:00:00Z", Actor: "ben", ActorKind: "employee", Action: "portal-login", Status: 200},
		{At: "2026-12-30T07:00:00Z", Actor: "x@y.test", ActorKind: "admin", Action: "disable-module", Target: "wiki", Status: 200},
	}}
	all := facts(t, state, "who_changed", map[string]string{"about": "sign in"})
	has(t, all, "failed to sign in", "sara.k", "ben did portal-login")
	hasNot(t, all, "disable-module")
	ben := facts(t, state, "who_changed", map[string]string{"about": "ben sign-in"})
	has(t, ben, "ben did portal-login")
	hasNot(t, ben, "sara.k")
	has(t, facts(t, state, "who_changed", nil), "failed to sign in", "disable-module")
	if !strings.Contains(whoChanged.Params[0].About, "sign") {
		t.Error("the model is not told sign-ins are left out")
	}
}
