package tools

import (
	"errors"
	"strings"
	"testing"
	"time"

	"it-platform/ai/internal/fakeplatform"
)

func logged() *fakeplatform.State {
	return &fakeplatform.State{
		Modules: []fakeplatform.Module{{ID: "wiki", Name: "Wiki", Status: "running"}},
		Log: []fakeplatform.Event{
			{At: "2026-12-30T09:00:00Z", Level: "error", Source: "platform", Message: "Wiki: exited with code 1"},
			{At: "2026-12-30T08:00:00Z", Level: "warn", Source: "wiki", Message: "database connection refused"},
			{At: "2026-12-30T07:00:00Z", Level: "error", Source: "chat", Message: "chat could not send"},
			{At: "2026-12-30T06:00:00Z", Level: "info", Source: "wiki", Message: "wiki started"},
			{At: "2026-12-30T05:00:00Z", Level: "error", Source: "platform", Message: "Chat: exited, see Wiki: page"},
		},
	}
}

func TestSearchLog(t *testing.T) {
	state := logged()
	got := facts(t, state, "search_log", map[string]string{"feature": "Wiki"})
	has(t, got, "exited with code 1", "database connection refused")
	hasNot(t, got, "chat could not send", "wiki started", "Chat: exited")
	if strings.Index(got, "exited with code 1") > strings.Index(got, "database connection") {
		t.Errorf("not newest first:\n%s", got)
	}
	from := "from=" + time.Now().AddDate(0, 0, -7).Format(time.DateOnly)
	if !strings.Contains(strings.Join(state.Seen, " "), from) {
		t.Errorf("no %s in %v", from, state.Seen)
	}
	has(t, facts(t, logged(), "search_log", map[string]string{"words": "refused"}), "database connection refused")
	hasNot(t, facts(t, logged(), "search_log", map[string]string{"words": "refused"}), "exited")
	hasNot(t, facts(t, logged(), "search_log", map[string]string{"feature": "wiki", "words": "REFUSED"}), "exited")
	has(t, facts(t, logged(), "search_log", map[string]string{"feature": "wiki", "level": "all"}), "wiki started")
	hasNot(t, facts(t, logged(), "search_log", map[string]string{"level": "error"}), "connection refused")
	has(t, facts(t, logged(), "search_log", map[string]string{"words": "nothing like this"}), "No matching log lines")
}

func TestSearchLogBadArgs(t *testing.T) {
	for _, args := range []map[string]string{{"days": "0"}, {"days": "31"}, {"days": "x"}, {"level": "debug"}} {
		if _, err := Run(t.Context(), admin(t, logged()), "search_log", args); !errors.Is(err, ErrBadArgs) {
			t.Errorf("%v: %v", args, err)
		}
	}
}

// A secret near the cut must not lose what marks it as one.
func TestSearchLogLongLine(t *testing.T) {
	state := &fakeplatform.State{Log: []fakeplatform.Event{{Level: "error", Source: "x", Message: strings.Repeat("a ", 95) + "bob@corp.test"}}}
	hasNot(t, facts(t, state, "search_log", nil), "bob@c")
}
