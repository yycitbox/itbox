package tools

import (
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

func TestHealth(t *testing.T) {
	state := &fakeplatform.State{
		Checks: []fakeplatform.Check{
			{Name: "Wiki", Status: "ok", Detail: "running"},
			{Name: "Chat", Status: "bad", Detail: "restarting"},
			{Name: "Disk space", Status: "warn", Detail: "94% used"},
			{Name: "Memory", Status: "ok", Detail: "40% used"},
		},
		History: []fakeplatform.Sample{
			{Time: "2026-12-23T00:00:00Z", Disk: 61, Mem: 40},
			{Time: "2026-12-27T00:00:00Z", Disk: 96, Mem: 80},
			{Time: "2026-12-30T00:00:00Z", Disk: 94, Mem: 41},
		},
	}
	got := facts(t, state, "health", nil)
	has(t, got, "[problem] Chat has a problem: restarting.", "[problem] Disk space has a problem: 94% used.",
		"[ok] Memory: 40% used.", "Disk use was 61% on 2026-12-23T00:00:00Z and is 94% now; the highest was 96%.",
		"Memory use was 40%")
	hasNot(t, got, "Wiki", "Every health check")

	got = facts(t, &fakeplatform.State{Checks: []fakeplatform.Check{{Name: "Wiki", Status: "ok"}}}, "health", nil)
	has(t, got, "[ok] Every health check that ran passed")
}

func TestHealthWithoutHistory(t *testing.T) {
	got := facts(t, &fakeplatform.State{
		Checks: []fakeplatform.Check{{Name: "Disk space", Status: "ok", Detail: "20% used"}},
		Fail:   map[string]int{"/api/health/history": 404},
	}, "health", nil)
	has(t, got, "Disk space: 20% used", "[unknown] Could not be read: health history.")
	got = facts(t, &fakeplatform.State{Fail: map[string]int{"/api/health/report": 500}}, "health", nil)
	has(t, got, "[unknown] Could not be read: health report.")
	hasNot(t, got, "passed")
}
