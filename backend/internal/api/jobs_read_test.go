package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"it-platform/backend/internal/access"
)

func (f *accessFixture) pass(t *testing.T, user string) string {
	t.Helper()
	g := f.grant(t, user, -time.Second, true)
	var p passed
	if code := f.exchange(g, g.Secret, &p); code != http.StatusOK {
		t.Fatal("pass:", code)
	}
	return p.Pass
}

// status is ask's code; -1 where a public route needs more of a server than
// the fixture has.
func (f *accessFixture) status(method, target, pass string) (code int) {
	defer func() {
		if recover() != nil {
			code = -1
		}
	}()
	code, _ = f.ask(method, target, pass, "")
	return code
}

// ask sends a request with a pass, and a sign-in too when token is given.
func (f *accessFixture) ask(method, target, pass, token string) (int, string) {
	r := httptest.NewRequest(method, target, nil)
	if pass != "" {
		r.AddCookie(&http.Cookie{Name: jobCookie, Value: pass})
	}
	if token != "" {
		r.AddCookie(&http.Cookie{Name: employeeCookie, Value: token})
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

var passParams = strings.NewReplacer("{id}", "1", "{grant}", "1", "{username}", "dana", "{calendar}", "c", "{uid}", "u", "{name}", "n")

func TestPassOpensOnlyTheListedPages(t *testing.T) {
	f := newAccessFixture(t)
	pass := f.pass(t, "sam")
	checked := 0
	err := chi.Walk(newMux(f.s), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if method == http.MethodGet && jobReads[route] {
			return nil
		}
		path := passParams.Replace(route)
		without := f.status(method, path, "")
		with := f.status(method, path, pass)
		if with != without {
			t.Errorf("%s %s: %d with a pass, %d without", method, route, with, without)
		}
		checked++
		return nil
	})
	if err != nil || checked < 100 {
		t.Fatal(checked, err)
	}
}

// who is whom a page would read as, asked through the middleware the router uses.
func (f *accessFixture) who(method, target, pass, token string) (name string) {
	h := f.s.jobMiddleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		session := ""
		if c, err := r.Cookie(employeeCookie); err == nil {
			session = c.Value
		}
		name, _ = f.s.requireEmployeeAuth(r.Context(), session)
	}))
	r := httptest.NewRequest(method, target, nil)
	r.AddCookie(&http.Cookie{Name: jobCookie, Value: pass})
	if token != "" {
		r.AddCookie(&http.Cookie{Name: employeeCookie, Value: token})
	}
	h.ServeHTTP(httptest.NewRecorder(), r)
	return name
}

func TestPassReadsAsItsOwner(t *testing.T) {
	f := newAccessFixture(t)
	pass := f.pass(t, "sam")
	for path := range jobReads {
		if got := f.who("GET", path, pass, ""); got != "sam" {
			t.Errorf("%s reads as %q", path, got)
		}
	}
	// Through the real router, a listed page gets past sign-in.
	if with, without := f.status("GET", "/api/portal/files", pass), f.status("GET", "/api/portal/files", ""); with == without || without != http.StatusUnauthorized {
		t.Fatal(with, without)
	}
	if code, _ := f.ask("GET", "/api/internal/access?module=tasks&by=session", pass, ""); code != http.StatusNoContent {
		t.Fatal("allowed module:", code)
	}
	if err := f.s.Access.Replace(t.Context(), access.Modules, []access.Off{
		{Group: "office", Module: "tasks"}, {Group: "office", Module: "fileshare-webdav"},
	}); err != nil {
		t.Fatal(err)
	}
	if code, _ := f.ask("GET", "/api/internal/access?module=tasks&by=session", pass, ""); code != http.StatusForbidden {
		t.Fatal("module off for the group:", code)
	}
	if code, _ := f.ask("GET", "/api/portal/files", pass, ""); code != http.StatusForbidden {
		t.Fatal("files off for the group:", code)
	}
}

func TestSignInCookieWinsOverPass(t *testing.T) {
	f := newAccessFixture(t)
	pass := f.pass(t, "sam")
	if got := f.who("GET", "/api/portal/me", pass, f.token["dana"]); got != "dana" {
		t.Fatal(got)
	}
	if got := f.who("GET", "/api/portal/me", pass, "stale"); got != "" {
		t.Fatal("a pass rescued a bad sign-in as", got)
	}
}

func TestPassRefusedOnLookAlikePaths(t *testing.T) {
	f := newAccessFixture(t)
	pass := f.pass(t, "sam")
	for _, c := range [][2]string{
		{"HEAD", "/api/portal/me"},
		{"POST", "/api/portal/me"},
		{"GET", "/api/portal/me/"},
		{"GET", "/api/portal/%6De"},
		{"GET", "/api/portal/files/../me"},
		{"GET", "/api/portal/files/delete"},
	} {
		if got := f.who(c[0], c[1], pass, ""); got != "" {
			t.Errorf("%s %s reads as %q", c[0], c[1], got)
		}
	}
}

func TestExpiredPassIsNothing(t *testing.T) {
	f := newAccessFixture(t)
	pass := f.pass(t, "sam")
	if _, err := f.s.DB.Exec(t.Context(), `UPDATE job_passes SET expires_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if got := f.who("GET", "/api/portal/me", pass, ""); got != "" {
		t.Fatal(got)
	}
}
