package fakeplatform

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewPages(t *testing.T) {
	state := &State{
		History:    []Sample{{Time: "2026-12-30T08:00:00Z", Disk: 61, Mem: 40}},
		ModuleLogs: map[string]string{"wiki": "one line\n"},
		Audit:      []AuditEntry{{Actor: "a@b.test", ActorKind: "admin", Action: "disable-user", Target: "ben", Status: 200}},
		Servers:    []Server{{Name: "second", Address: "10.0.0.9", Status: "online"}},
		VPN:        VPN{Available: true, Users: []VPNUser{{Username: "ben", HasAccess: true}}},
		Log: []Event{
			{Level: "error", Source: "wiki", Message: "wiki broke"},
			{Level: "warn", Source: "chat", Message: "chat slow"},
			{Level: "info", Source: "wiki", Message: "wiki started"},
		},
	}
	server := httptest.NewServer(state.Handler())
	defer server.Close()
	get := func(path, cookie string) (int, string, string) {
		req, _ := http.NewRequest("GET", server.URL+path, nil)
		req.AddCookie(&http.Cookie{Name: cookie, Value: AdminSession})
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, res.Header.Get("Content-Type"), string(body)
	}
	for path, want := range map[string]string{
		"/api/health/history":    `"samples":[{"t":"2026-12-30T08:00:00Z","disk":61`,
		"/api/modules/wiki/logs": "one line",
		"/api/audit":             `"target":"ben"`,
		"/api/servers":           `"name":"second"`,
		"/api/vpn/users":         `"has_access":true`,
	} {
		status, kind, body := get(path, "itp_session")
		if status != 200 || !strings.Contains(body, want) {
			t.Errorf("%s: %d %s", path, status, body)
		}
		if strings.HasSuffix(path, "logs") && !strings.HasPrefix(kind, "text/plain") {
			t.Errorf("%s: %s", path, kind)
		}
		if status, _, _ := get(path, "itp_employee_session"); status != 401 {
			t.Errorf("%s: an employee got %d", path, status)
		}
	}
	for query, want := range map[string][]string{
		"source=wiki":          {"wiki broke", "wiki started"},
		"level=warn":           {"wiki broke", "chat slow"},
		"level=error":          {"wiki broke"},
		"search=slow":          {"chat slow"},
		"limit=1":              {"wiki broke"},
		"level=warn&source=no": {},
	} {
		_, _, body := get("/api/system-log?"+query, "itp_session")
		if got := strings.Count(body, `"message"`); got != len(want) {
			t.Errorf("%s: %s", query, body)
		}
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Errorf("%s: no %q in %s", query, w, body)
			}
		}
	}
	if len(state.Seen) == 0 || !strings.HasPrefix(state.Seen[0], "GET /api/") {
		t.Errorf("seen %v", state.Seen)
	}
}
