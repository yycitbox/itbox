package tools

import (
	"errors"
	"strings"
	"testing"

	"it-platform/ai/internal/platform"
)

// One valid call of every tool. A new tool must be added here.
var sample = map[string]map[string]string{
	"find_person": {"name": "sara"}, "access": {"person": "sara.k"}, "features": {}, "health": {},
	"search_log": {"feature": "wiki"}, "module_log": {"feature": "wiki"}, "who_changed": {}, "backups": {},
	"updates": {}, "servers": {}, "vpn": {}, "guide": {"topic": "wiki"},
}

func TestRights(t *testing.T) {
	tools := For(platform.Admin)
	if len(tools) != 12 || len(For(platform.Staff)) != 0 || len(For(platform.Nobody)) != 0 {
		t.Fatalf("%d admin, %d staff, %d nobody", len(tools), len(For(platform.Staff)), len(For(platform.Nobody)))
	}
	for _, tool := range tools {
		args, ok := sample[tool.Name]
		if !ok || tool.About == "" {
			t.Errorf("%s: no sample call or description", tool.Name)
			continue
		}
		state := office()
		found, err := Run(t.Context(), admin(t, state), tool.Name, args)
		if err != nil || len(found) == 0 || strings.Contains(worded(found), "not allowed") {
			t.Errorf("%s as admin: %v\n%s", tool.Name, err, worded(found))
		}
		for _, seen := range state.Seen {
			if !strings.HasPrefix(seen, "GET ") {
				t.Errorf("%s: %s", tool.Name, seen)
			}
		}
		for _, cookie := range []string{"itp_employee_session", ""} {
			state := office()
			found, err := Run(t.Context(), on(t, state, cookie), tool.Name, args)
			if !errors.Is(err, ErrNotAllowed) || len(found) != 0 || len(state.Seen) != 0 {
				t.Errorf("%s with %q: %v, %v, asked %v", tool.Name, cookie, found, err, state.Seen)
			}
		}
		if tool.Name == "guide" { // reads nothing from the platform
			continue
		}
		// A session the platform no longer accepts gets nothing.
		refused := office()
		refused.Fail = map[string]int{}
		for _, path := range []string{"/api/users", "/api/access", "/api/modules", "/api/health/report", "/api/health/history",
			"/api/system-log", "/api/modules/wiki/logs", "/api/audit", "/api/backup/config", "/api/backup/history",
			"/api/platform/update", "/api/servers", "/api/vpn/users"} {
			refused.Fail[path] = 401
		}
		found, err = Run(t.Context(), admin(t, refused), tool.Name, args)
		if err != nil || len(found) == 0 {
			t.Errorf("%s refused: %v, %v", tool.Name, found, err)
		}
		for _, f := range found {
			if f.Code != "not_allowed" {
				t.Errorf("%s refused: stated %s", tool.Name, English(f))
			}
		}
	}
}
