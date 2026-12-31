package tools

import (
	"errors"
	"fmt"
	"testing"

	"it-platform/ai/internal/fakeplatform"
)

func office() *fakeplatform.State {
	return &fakeplatform.State{
		Users: []fakeplatform.User{
			{Username: "sara.k", Name: "Sara Karimi", Groups: []string{"sales"}},
			{Username: "sara.m", Name: "Sara Moradi"},
			{Username: "ali", Name: "Ali Rezaei", Disabled: true},
		},
		Off:      []fakeplatform.Off{{Group: "sales", Module: "wiki"}},
		Governed: []string{"wiki", "chat"},
		Modules: []fakeplatform.Module{
			{ID: "wiki", Name: "Wiki", Status: "running", Version: "1.0.0"},
			{ID: "chat", Name: "Chat", Status: "stopped", Version: "1.1.0"},
			{ID: "voip", Name: "Phone System", Status: "running", Server: "second", Offline: true},
			{ID: "email", Name: "Email"},
		},
	}
}

func TestAccessOnePerson(t *testing.T) {
	got := facts(t, office(), "access", map[string]string{"person": "Sara Karimi", "feature": "wiki"})
	has(t, got, "[problem] Sara Karimi may not use Wiki", "sales")
	has(t, facts(t, office(), "access", map[string]string{"person": "Sara Moradi", "feature": "Wiki"}), "[ok] Sara Moradi may use Wiki.")
	all := facts(t, office(), "access", map[string]string{"person": "sara.k"})
	has(t, all, "may not use Wiki", "may use Chat")
	hasNot(t, all, "Email")
	has(t, facts(t, office(), "access", map[string]string{"person": "sara", "feature": "wiki"}), "Sara Karimi (sara.k), Sara Moradi (sara.m)")
	has(t, facts(t, office(), "access", map[string]string{"person": "ali", "feature": "wiki"}), "The account of Ali Rezaei is disabled.")
	has(t, facts(t, office(), "access", map[string]string{"person": "sara.k", "feature": "voip"}), "not controlled by groups")
	has(t, facts(t, office(), "access", map[string]string{"person": "sara.k", "feature": "email"}), "Email is not installed.")
}

func TestAccessWhoCan(t *testing.T) {
	got := facts(t, office(), "access", map[string]string{"feature": "wiki"})
	has(t, got, "may use Wiki (1): Sara Moradi.", "may not use Wiki (2): Sara Karimi, Ali Rezaei.")

	many := office()
	many.Users = nil
	for i := range 300 {
		many.Users = append(many.Users, fakeplatform.User{Username: fmt.Sprintf("u%d", i), Name: fmt.Sprintf("Person Number %d", i)})
	}
	got = facts(t, many, "access", map[string]string{"feature": "wiki"})
	has(t, got, "(300)", "…")
	if len([]rune(got)) > maxChars {
		t.Errorf("%d characters", len([]rune(got)))
	}
}

func TestAccessNeedsAnArgument(t *testing.T) {
	if _, err := Run(t.Context(), admin(t, office()), "access", nil); !errors.Is(err, ErrBadArgs) {
		t.Errorf("err %v", err)
	}
}

// Without the rules nothing is said about who may.
func TestAccessUnreadable(t *testing.T) {
	state := office()
	state.Fail = map[string]int{"/api/access": 500}
	got := facts(t, state, "access", map[string]string{"person": "sara.k", "feature": "wiki"})
	has(t, got, "[unknown] Could not be read: access.")
	hasNot(t, got, "may use", "may not use")
}
