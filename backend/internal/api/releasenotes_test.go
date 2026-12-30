package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestParseChangelog(t *testing.T) {
	text := "<!--\n- not a note\n-->\nIntro.\n- not this either\n\n## 1.7.0\n\n### Core\n- Choose the office\n  time zone.\n- Second.\n\n### Phone System\n- QR setup.\n\n## 1.6.1\n### Core\n- Old.\n"
	got := parseChangelog(strings.ReplaceAll(text, "\n", "\r\n"))
	want := []ReleaseNotes{
		{Version: "1.7.0", Sections: []ReleaseSection{
			{Title: "Core", Items: []string{"Choose the office time zone.", "Second."}},
			{Title: "Phone System", Items: []string{"QR setup."}},
		}},
		{Version: "1.6.1", Sections: []ReleaseSection{{Title: "Core", Items: []string{"Old."}}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func versionsOf(notes []ReleaseNotes) (out []string) {
	for _, n := range notes {
		out = append(out, n.Version)
	}
	return out
}

func TestReleaseNotesRange(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for _, v := range []string{"1.9.0", "1.8.0", "1.7.0", "1.6.1"} {
			w.Write([]byte("## " + v + "\n### Core\n- x\n"))
		}
	}))
	defer srv.Close()
	t.Setenv("UPDATE_CHANGELOG_URL", srv.URL)
	s := &Server{}
	if got := versionsOf(s.releaseNotes(t.Context(), "1.6.1", "1.8.0")); !reflect.DeepEqual(got, []string{"1.8.0", "1.7.0"}) {
		t.Errorf("behind: %v", got)
	}
	if got := versionsOf(s.releaseNotes(t.Context(), "1.8.0", "1.8.0")); !reflect.DeepEqual(got, []string{"1.8.0"}) {
		t.Errorf("up to date: %v", got)
	}
}

func TestReleaseNotesMissing(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		http.NotFound(w, nil)
	}))
	defer srv.Close()
	t.Setenv("UPDATE_CHANGELOG_URL", srv.URL)
	s := &Server{}
	for range 2 {
		if got := s.releaseNotes(t.Context(), "1.6.1", "1.7.0"); got == nil || len(got) != 0 {
			t.Errorf("got %#v", got)
		}
	}
	if calls != 1 {
		t.Errorf("fetched %d times", calls)
	}
}

// Closing the tab mid-load must not leave everyone without notes.
func TestReleaseNotesSurviveAnAbandonedRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("## 1.7.0\n### Core\n- x\n"))
	}))
	defer srv.Close()
	t.Setenv("UPDATE_CHANGELOG_URL", srv.URL)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s := &Server{}
	if got := s.releaseNotes(ctx, "1.6.1", "1.7.0"); len(got) != 1 {
		t.Errorf("got %v", got)
	}
}
