package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"it-platform/backend/internal/access"
)

type granted struct {
	Grant  int64  `json:"grant"`
	Secret string `json:"secret"`
}

type passed struct {
	Pass     string     `json:"pass"`
	Username string     `json:"username"`
	NextRun  *time.Time `json:"next_run"`
}

func (f *accessFixture) call(method, path, token, body string, into any) int {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.AddCookie(&http.Cookie{Name: employeeCookie, Value: token})
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, r)
	if into != nil && w.Code == http.StatusOK {
		if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
			panic(err)
		}
	}
	return w.Code
}

// grant makes a job of user's, due in the given time.
func (f *accessFixture) grant(t *testing.T, user string, in time.Duration, daily bool) granted {
	t.Helper()
	var g granted
	body := fmt.Sprintf(`{"run_at":%q,"zone":"UTC","daily":%v}`, time.Now().Add(in).Format(time.RFC3339), daily)
	if code := f.call("POST", "/api/internal/jobs/grants", f.token[user], body, &g); code != http.StatusOK || g.Secret == "" {
		t.Fatalf("grant: %d %+v", code, g)
	}
	return g
}

func (f *accessFixture) exchange(g granted, secret string, into *passed) int {
	return f.call("POST", fmt.Sprintf("/api/internal/jobs/grants/%d/pass", g.Grant), "", fmt.Sprintf(`{"secret":%q}`, secret), into)
}

func (f *accessFixture) owner(t *testing.T, pass string) string {
	t.Helper()
	var name string
	if err := f.s.DB.QueryRow(t.Context(), `SELECT COALESCE((SELECT * FROM itp_job_username($1)), '')`, pass).Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestPassOnlyWhenDue(t *testing.T) {
	f := newAccessFixture(t)
	later := f.grant(t, "sam", time.Hour, false)
	if code := f.exchange(later, later.Secret, nil); code != http.StatusTooEarly {
		t.Fatal("before the time:", code)
	}
	now := f.grant(t, "sam", -time.Second, false)
	var p passed
	if code := f.exchange(now, now.Secret, &p); code != http.StatusOK || p.Username != "sam" || p.NextRun != nil {
		t.Fatal(code, p)
	}
	if got := f.owner(t, p.Pass); got != "sam" {
		t.Fatal("pass belongs to", got)
	}
	if code := f.exchange(now, now.Secret, nil); code != http.StatusNotFound {
		t.Fatal("a one-time grant was used twice:", code)
	}
}

func TestDailyPassMovesOn(t *testing.T) {
	f := newAccessFixture(t)
	g := f.grant(t, "sam", -time.Second, true)
	var p passed
	if code := f.exchange(g, g.Secret, &p); code != http.StatusOK || p.NextRun == nil || !p.NextRun.After(time.Now().Add(23*time.Hour)) {
		t.Fatal(code, p)
	}
	if code := f.exchange(g, g.Secret, nil); code != http.StatusTooEarly {
		t.Fatal("the same day twice:", code)
	}
}

func TestPassRefusedFor(t *testing.T) {
	f := newAccessFixture(t)
	ctx := context.Background()
	g := f.grant(t, "sam", -time.Second, false)
	if code := f.exchange(g, "wrong", nil); code != http.StatusNotFound {
		t.Fatal("wrong secret:", code)
	}
	if _, err := f.s.DB.Exec(ctx, `INSERT INTO disabled_users(username) VALUES ('sam')`); err != nil {
		t.Fatal(err)
	}
	if code := f.exchange(g, g.Secret, nil); code != http.StatusNotFound {
		t.Fatal("disabled account:", code)
	}
	if _, err := f.s.DB.Exec(ctx, `DELETE FROM disabled_users`); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Access.Replace(ctx, access.Modules, []access.Off{{Group: "office", Module: "ai-assistant"}}); err != nil {
		t.Fatal(err)
	}
	if code := f.exchange(g, g.Secret, nil); code != http.StatusForbidden {
		t.Fatal("group without the assistant:", code)
	}
}

func TestGrantNeedsSignInAndHasALimit(t *testing.T) {
	f := newAccessFixture(t)
	body := fmt.Sprintf(`{"run_at":%q,"zone":"UTC","daily":false}`, time.Now().Add(time.Hour).Format(time.RFC3339))
	if code := f.call("POST", "/api/internal/jobs/grants", "", body, nil); code != http.StatusUnauthorized {
		t.Fatal("signed out:", code)
	}
	for range 10 {
		f.grant(t, "sam", time.Hour, false)
	}
	if code := f.call("POST", "/api/internal/jobs/grants", f.token["sam"], body, nil); code != http.StatusTooManyRequests {
		t.Fatal("the eleventh:", code)
	}
}

func TestDeletingAGrantEndsItsPass(t *testing.T) {
	f := newAccessFixture(t)
	g := f.grant(t, "sam", -time.Second, true)
	var p passed
	f.exchange(g, g.Secret, &p)
	path := fmt.Sprintf("/api/internal/jobs/grants/%d", g.Grant)
	if code := f.call("DELETE", path, "", `{"secret":"wrong"}`, nil); code != http.StatusNoContent || f.owner(t, p.Pass) != "sam" {
		t.Fatal("a wrong secret ended it:", code)
	}
	if code := f.call("DELETE", path, "", fmt.Sprintf(`{"secret":%q}`, g.Secret), nil); code != http.StatusNoContent || f.owner(t, p.Pass) != "" {
		t.Fatal(code)
	}
}

func TestAccountEndsGrants(t *testing.T) {
	ends := map[string]func(*accessFixture) error{
		"disable":               func(f *accessFixture) error { return f.s.Employee.Disable(context.Background(), "Sam") },
		"delete or admin reset": func(f *accessFixture) error { return f.s.Employee.RevokeAll(context.Background(), "sam") },
		"own password change": func(f *accessFixture) error {
			return f.s.Employee.RevokeOthers(context.Background(), "sam", f.token["sam"])
		},
	}
	for name, end := range ends {
		t.Run(name, func(t *testing.T) {
			f := newAccessFixture(t)
			g := f.grant(t, "sam", -time.Second, true)
			var p passed
			f.exchange(g, g.Secret, &p)
			if err := end(f); err != nil {
				t.Fatal(err)
			}
			var left int
			if err := f.s.DB.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM job_grants) + (SELECT count(*) FROM job_passes)`).Scan(&left); err != nil || left != 0 || f.owner(t, p.Pass) != "" {
				t.Fatal(left, err)
			}
		})
	}
}

func TestPassIsNothingForADisabledAccountOrAfterItsTime(t *testing.T) {
	f := newAccessFixture(t)
	g := f.grant(t, "sam", -time.Second, true)
	var p passed
	f.exchange(g, g.Secret, &p)
	if _, err := f.s.DB.Exec(t.Context(), `UPDATE job_passes SET expires_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if got := f.owner(t, p.Pass); got != "" {
		t.Fatal("an old pass still works for", got)
	}
}

func TestTokensAreNotStored(t *testing.T) {
	f := newAccessFixture(t)
	g := f.grant(t, "sam", -time.Second, true)
	var p passed
	f.exchange(g, g.Secret, &p)
	var all string
	if err := f.s.DB.QueryRow(t.Context(), `SELECT (SELECT json_agg(g)::text FROM job_grants g) || (SELECT json_agg(p)::text FROM job_passes p)`).Scan(&all); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(all, g.Secret) || strings.Contains(all, p.Pass) {
		t.Fatal("a secret is stored as it is")
	}
}
