package tools

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

func TestEveryModuleHasANote(t *testing.T) {
	manifests, _ := filepath.Glob("../../../../*/manifest.yaml")
	if len(manifests) < 10 {
		t.Fatalf("found %d modules", len(manifests))
	}
	for _, m := range manifests {
		id := filepath.Base(filepath.Dir(m))
		if _, err := os.Stat("notes/" + id + ".md"); err != nil {
			t.Errorf("no note for %s", id)
		}
	}
}

func TestNotesShape(t *testing.T) {
	entries, err := notes.ReadDir("notes")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		text, _ := notes.ReadFile("notes/" + e.Name())
		title, _, sections := parse(string(text))
		if title == "" || len(sections) != 3 {
			t.Errorf("%s: title %q, %d sections", e.Name(), title, len(sections))
			continue
		}
		for i, want := range []string{"What it does: ", "Needs: ", "When it fails: "} {
			if !strings.HasPrefix(sections[i], want) || len([]rune(sections[i])) > 550 {
				t.Errorf("%s: section %d: %d characters: %.40s", e.Name(), i, len([]rune(sections[i])), sections[i])
			}
		}
		if n := len([]rune(string(text))); n > 1200 {
			t.Errorf("%s: %d characters", e.Name(), n)
		}
	}
}

func TestGuide(t *testing.T) {
	ask := func(topic string) string {
		return facts(t, &fakeplatform.State{}, "guide", map[string]string{"topic": topic})
	}
	has(t, ask("wiki will not start"), "OfficeMarmot notes, Wiki: What it does", "When it fails")
	has(t, ask("phone"), "Phone System", "5060")
	has(t, ask("how does backup work"), "OfficeMarmot notes, Backup:")
	has(t, ask("zzz qqq"), "[unknown] OfficeMarmot has no note about zzz qqq.")
	has(t, ask("the is not"), "no note about")
	// Every note, asked by its own title, arrives whole.
	entries, _ := notes.ReadDir("notes")
	for _, e := range entries {
		text, _ := notes.ReadFile("notes/" + e.Name())
		title, _, _ := parse(string(text))
		got := ask(title)
		has(t, got, "OfficeMarmot notes, "+title+": What it does", "OfficeMarmot notes, "+title+": When it fails")
		hasNot(t, got, "left out")
	}
	if _, err := Run(t.Context(), on(t, &fakeplatform.State{}, "itp_employee_session"), "guide", map[string]string{"topic": "wiki"}); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("staff: %v", err)
	}
}

// The note says how, not only that it can be done.
func TestUsersNoteSaysHowToTurnAFeatureOffForAGroup(t *testing.T) {
	text, err := notes.ReadFile("notes/users-and-access.md")
	if err != nil || !strings.Contains(string(text), "To stop a group using a feature") {
		t.Error(err)
	}
}
