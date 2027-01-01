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
	// A small model shifts the Persian weekdays, so code names them.
	for body, want := range map[string]string{
		`{"text":"See you Tuesday or thursday","do":"translate","to":"fa"}`: "See you سه‌شنبه or پنجشنبه",
		`{"text":"سه‌شنبه یا پنج شنبه، شنبه","do":"translate","to":"en"}`:   "Tuesday یا Thursday، Saturday",
		`{"text":"دوشنبه","do":"translate","to":"fr"}`:                      "Monday",
		`{"text":"Tuesday","do":"fix"}`:                                     "Tuesday",
	} {
		f.sent = nil
		f.do("POST", "/api/portal/ai/write", "ann", body)
		if !strings.Contains(f.sent[0], want) {
			t.Error(body, f.sent[0])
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
