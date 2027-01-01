package tools

import (
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

func TestUpdates(t *testing.T) {
	got := facts(t, &fakeplatform.State{
		Platform: fakeplatform.Update{Current: "1.6.1", Latest: "1.7.0", Available: true},
		Modules:  []fakeplatform.Module{{ID: "wiki", Name: "Wiki", Status: "running", Version: "1.0.0", Latest: "1.1.0"}},
	}, "updates", nil)
	has(t, got, "[problem] OfficeMarmot 1.7.0 is available; this server has 1.6.1.", "Wiki has a newer version, 1.1.0.")
	got = facts(t, &fakeplatform.State{Platform: fakeplatform.Update{Current: "1.6.1"}}, "updates", nil)
	has(t, got, "[unknown] Whether a newer OfficeMarmot exists is not known", "[unknown] No newer module version is known")
	hasNot(t, got, "up to date")
	got = facts(t, &fakeplatform.State{Platform: fakeplatform.Update{Current: "1.7.0", Latest: "1.7.0"}}, "updates", nil)
	has(t, got, "[ok] OfficeMarmot is up to date (1.7.0).")
}
