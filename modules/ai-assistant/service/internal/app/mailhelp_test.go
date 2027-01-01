package app

import (
	"strings"
	"testing"
)

func TestHelpWithADraft(t *testing.T) {
	f := mailFixture(t)
	const draft = `"text":"i cant come tomorow"`
	for do, want := range map[string]string{
		`"do":"fix"`:                 "spelling",
		`"do":"shorten"`:             "shorter",
		`"do":"translate","to":"fa"`: "Persian",
		`"do":"translate","to":"en"`: "English",
	} {
		f.sent = nil
		status, out := f.do("POST", "/api/portal/ai/write", "ann", "{"+draft+","+do+"}")
		if status != 200 || out["text"] != "Three weeks." {
			t.Fatal(do, status, out)
		}
		if !strings.Contains(f.sent[0], want) || !strings.Contains(f.sent[0], "tomorow") {
			t.Error(do, f.sent[0])
		}
	}
	for body, want := range map[string]int{
		"{" + draft + `,"do":"delete"}`:                           400,
		"{" + draft + `,"do":"translate","to":"xx"}`:              400,
		`{"text":" ","do":"fix"}`:                                 400,
		`{"text":"` + strings.Repeat("a", 7000) + `","do":"fix"}`: 400,
	} {
		if status, _ := f.do("POST", "/api/portal/ai/write", "ann", body); status != want {
			t.Errorf("%.60s: %d", body, status)
		}
	}
	for who, want := range map[string]int{"": 401, "cat": 403} {
		if status, _ := f.do("POST", "/api/portal/ai/write", who, "{"+draft+`,"do":"fix"}`); status != want {
			t.Error(who, status)
		}
	}
}
