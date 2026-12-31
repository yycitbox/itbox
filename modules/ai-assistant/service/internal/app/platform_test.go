package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"it-platform/ai/internal/fakeplatform"
	"it-platform/ai/internal/platform"
)

func TestCleanHidesSecretsAndEmails(t *testing.T) {
	got := platform.Clean(`login sara@corp.test password=hunter2 Authorization: Bearer abcdef123456`)
	for _, leak := range []string{"sara@corp.test", "hunter2", "abcdef123456"} {
		if strings.Contains(got, leak) {
			t.Errorf("%q still in %q", leak, got)
		}
	}
}

// onFake is an App reading a made-up platform, and a request from its admin.
func onFake(t *testing.T, state *fakeplatform.State) (*App, *http.Request) {
	t.Helper()
	server := httptest.NewServer(state.Handler())
	t.Cleanup(server.Close)
	a := New(nil)
	a.Platform = server.URL
	r := httptest.NewRequest("POST", "/api/ai/check", nil)
	r.AddCookie(&http.Cookie{Name: adminCookie, Value: fakeplatform.AdminSession})
	return a, r
}

func TestReadGathersTheSystem(t *testing.T) {
	a, r := onFake(t, &fakeplatform.State{
		Users:    []fakeplatform.User{{Username: "sara", Name: "Sara Karimi", Groups: []string{"sales"}, Locked: true}},
		Off:      []fakeplatform.Off{{Group: "sales", Module: "wiki"}},
		Governed: []string{"wiki"},
		Modules:  []fakeplatform.Module{{ID: "wiki", Name: "Wiki", Status: "running", Version: "1.0.0", Latest: "1.1.0"}},
		Checks:   []fakeplatform.Check{{Name: "Wiki", Status: "bad", Detail: "mail bob@corp.test"}},
		Schedule: "daily", Destination: "local",
		Runs:     []fakeplatform.Run{{Kind: "backup", Status: "error", Error: "password=hunter2 refused"}},
		Log:      []fakeplatform.Event{{Level: "error", Source: "wiki", Message: "token=abc123 rejected"}},
		Platform: fakeplatform.Update{Current: "1.6.1", Latest: "1.7.0", Available: true},
	})
	s := a.read(t.Context(), r)
	if len(s.failed) != 0 {
		t.Fatalf("failed: %v", s.failed)
	}
	got := fmt.Sprintf("%+v", *s)
	for _, want := range []string{"sara", "Locked:true", "Latest:1.1.0", "daily", "1.7.0", "Status:error"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %s", want, got)
		}
	}
	for _, leak := range []string{"bob@corp.test", "hunter2", "abc123"} {
		if strings.Contains(got, leak) {
			t.Errorf("%q still in %s", leak, got)
		}
	}
}

// The fake sends a storage key with the backup settings, as the platform does.
func TestReadKeepsNoBackupSecrets(t *testing.T) {
	a, r := onFake(t, &fakeplatform.State{Schedule: "daily", Destination: "aws"})
	if got := fmt.Sprintf("%+v", *a.read(t.Context(), r)); strings.Contains(got, fakeplatform.StorageKey) {
		t.Errorf("the storage key was kept: %s", got)
	}
}

func TestReadOneFailureLeavesTheRest(t *testing.T) {
	a, r := onFake(t, &fakeplatform.State{
		Checks: []fakeplatform.Check{{Name: "Wiki", Status: "ok"}},
		Fail:   map[string]int{"/api/users": 500, "/api/access": 401},
	})
	s := a.read(t.Context(), r)
	if !s.failed[partUsers] || !s.failed[partAccess] || s.failed[partHealth] || len(s.checks) != 1 {
		t.Errorf("failed %v, checks %v", s.failed, s.checks)
	}
}

func TestReadAsksForRecentLogLinesAndSeesSecondServers(t *testing.T) {
	state := &fakeplatform.State{Modules: []fakeplatform.Module{{ID: "voip", Name: "Phone System", Status: "stopped", Server: "hall", Offline: true}}}
	var asked sync.Map
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Store(r.URL.Path, r.URL.RawQuery)
		state.Handler().ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	a, r := onFake(t, state)
	a.Platform = server.URL
	s := a.read(t.Context(), r)
	query, _ := asked.Load("/api/system-log")
	if want := "from=" + time.Now().AddDate(0, 0, -logDays).Format(time.DateOnly); !strings.Contains(fmt.Sprint(query), want) {
		t.Errorf("query %q has no %q", query, want)
	}
	if len(s.modules) != 1 || s.modules[0].Server != "hall" || !s.modules[0].Offline {
		t.Errorf("modules %+v", s.modules)
	}
}
