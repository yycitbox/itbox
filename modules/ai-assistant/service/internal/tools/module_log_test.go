package tools

import (
	"fmt"
	"strings"
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

func TestModuleLog(t *testing.T) {
	var log strings.Builder
	for i := range 500 {
		fmt.Fprintf(&log, "line %d token=abc%d from x%d@corp.test\n", i, i, i)
	}
	state := &fakeplatform.State{
		Modules:    []fakeplatform.Module{{ID: "wiki", Name: "Wiki", Status: "stopped"}},
		ModuleLogs: map[string]string{"wiki": log.String(), "platform": "platform line\n"},
	}
	got := facts(t, state, "module_log", map[string]string{"feature": "Wiki"})
	has(t, got, "line 499 ", "earlier lines were left out")
	hasNot(t, got, "line 0 ", "abc499", "@corp.test")
	if n := len([]rune(got)); n > maxChars {
		t.Errorf("%d characters", n)
	}
	if strings.Index(got, "line 498 ") > strings.Index(got, "line 499 ") {
		t.Errorf("out of order:\n%s", got)
	}
	got = facts(t, state, "module_log", map[string]string{"feature": "wiki", "contains": "LINE 42 "})
	has(t, got, "line 42 ")
	hasNot(t, got, "line 499")
	has(t, facts(t, state, "module_log", map[string]string{"feature": "wiki", "contains": "zzz"}), "No matching log lines")
	has(t, facts(t, state, "module_log", map[string]string{"feature": "platform"}), "platform line")
}

func TestModuleLogUnknownFeature(t *testing.T) {
	state := &fakeplatform.State{Modules: []fakeplatform.Module{{ID: "wiki", Name: "Wiki", Status: "running"}, {ID: "chat", Name: "Chat"}}}
	for _, said := range []string{"../etc", "chat"} {
		facts(t, state, "module_log", map[string]string{"feature": said})
	}
	for _, seen := range state.Seen {
		if strings.Contains(seen, "/logs") {
			t.Errorf("asked for %s", seen)
		}
	}
}

// Docker stamps each line and the program often stamps it again.
func TestModuleLogKeepsOneTime(t *testing.T) {
	state := &fakeplatform.State{ModuleLogs: map[string]string{"platform": "2026-12-31T02:24:10.910190219Z [itp-wiki-wiki-1] 2026/12/31 02:24:10 wiki module listening\n"}}
	got := facts(t, state, "module_log", map[string]string{"feature": "platform"})
	has(t, got, "Log: 2026-12-31T02:24:10Z wiki module listening")
}
