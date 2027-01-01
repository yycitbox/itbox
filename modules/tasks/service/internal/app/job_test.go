package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// readOnly is the same database, where any write fails.
func readOnly(t *testing.T, db *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	cfg := db.Config()
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	ro, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ro.Close)
	return ro
}

// jobAsks sends a request with ann's job pass and no sign-in.
func jobAsks(h http.Handler, method, path string) int {
	r := httptest.NewRequest(method, path, nil)
	r.AddCookie(&http.Cookie{Name: "itp_job_pass", Value: "job_ann"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code
}

func TestAJobReadsBoardsAndChangesNothing(t *testing.T) {
	f := newFixture(t)
	if code, out := f.call("ann", "POST", "/api/portal/tasks/boards", `{"name":"Work"}`); code >= 300 {
		t.Fatal(code, out)
	}
	var id string
	if err := f.a.DB.QueryRow(t.Context(), `SELECT id::text FROM task_boards`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	a := *f.a
	a.DB = readOnly(t, f.a.DB)
	h := a.Handler()
	for _, path := range []string{"/api/portal/tasks/boards", "/api/portal/tasks/boards/" + id} {
		if code := jobAsks(h, "GET", path); code != http.StatusOK {
			t.Error(path, code)
		}
	}
	for _, c := range [][2]string{{"POST", "/api/portal/tasks/boards"}, {"DELETE", "/api/portal/tasks/boards/" + id}, {"GET", "/api/portal/tasks/people"}, {"GET", "/api/portal/tasks/boards/" + id + "/archived"}} {
		if code := jobAsks(h, c[0], c[1]); code != http.StatusUnauthorized {
			t.Error(c, code)
		}
	}
}
