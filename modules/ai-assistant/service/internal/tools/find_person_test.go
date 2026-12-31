package tools

import (
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

func TestFindPerson(t *testing.T) {
	state := &fakeplatform.State{Users: []fakeplatform.User{
		{Username: "sara.k", Name: "Sara Karimi", Groups: []string{"sales"}, Disabled: true},
		{Username: "sara.m", Name: "Sara Moradi", Locked: true, LastLogin: "2026-12-29T08:00:00Z"},
		{Username: "ali", Name: "Ali Rezaei"},
	}}
	got := facts(t, state, "find_person", map[string]string{"name": "sara"})
	has(t, got, "Sara Karimi", "sara.k", "sales", "Sara Moradi",
		"[problem] The account of Sara Karimi is disabled.", "[problem] The account of Sara Moradi is locked",
		"2026-12-29", "Sara Karimi has never signed in")
	hasNot(t, got, "Rezaei")
	has(t, facts(t, state, "find_person", map[string]string{"name": "Sara Karimi"}), "sara.k")
	hasNot(t, facts(t, state, "find_person", map[string]string{"name": "Sara Karimi"}), "sara.m")
	has(t, facts(t, state, "find_person", map[string]string{"name": "Sar"}), "[unknown] No account matches Sar.")
}

func TestFindPersonArabicLetters(t *testing.T) {
	state := &fakeplatform.State{Users: []fakeplatform.User{{Username: "ali", Name: "علي كريمي"}}}
	has(t, facts(t, state, "find_person", map[string]string{"name": "علی کریمی"}), "(ali)")
}

func TestFindPersonNoDirectory(t *testing.T) {
	got := facts(t, &fakeplatform.State{NoDir: true}, "find_person", map[string]string{"name": "sara"})
	has(t, got, "[unknown]")
	hasNot(t, got, "No account")
}
