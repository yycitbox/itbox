package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The same file in every module that a job may read; see jobpass.go.

func jobDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := t.Context()
	schema := fmt.Sprintf("j%d", time.Now().UnixNano())
	owner, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		owner.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		owner.Close(context.Background())
	})
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	// What the platform owns.
	if _, err := owner.Exec(ctx, "CREATE SCHEMA "+schema+"; SET search_path = "+schema+`;
		CREATE FUNCTION itp_job_username(t text) RETURNS SETOF text LANGUAGE sql AS
			$$ SELECT 'sam'::text WHERE t = 'job_ok' $$;
		CREATE FUNCTION itp_employee_username(t text) RETURNS SETOF text LANGUAGE sql AS
			$$ SELECT 'dana'::text WHERE t = 'signed-in' $$`); err != nil {
		t.Fatal(err)
	}
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}

func TestJobPass(t *testing.T) {
	db := jobDB(t)
	var as string
	var job bool
	h := Jobs(db, []string{"/api/portal/x", "/api/portal/x/{id}"}, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("itp_employee_session"); err == nil {
			as, _ = ValidateEmployeeSession(r.Context(), db, c.Value)
		}
		job = IsJob(r.Context())
	}))
	for _, c := range []struct{ method, path, pass, signIn, want string }{
		{"GET", "/api/portal/x", "job_ok", "", "sam"},
		{"GET", "/api/portal/x?q=1", "job_ok", "", "sam"},
		{"GET", "/api/portal/x/42", "job_ok", "", "sam"},
		{"GET", "/api/portal/x", "job_wrong", "", ""},
		{"POST", "/api/portal/x", "job_ok", "", ""},
		{"HEAD", "/api/portal/x", "job_ok", "", ""},
		{"DELETE", "/api/portal/x/42", "job_ok", "", ""},
		{"GET", "/api/portal/x/", "job_ok", "", ""},
		{"GET", "/api/portal/x/abc", "job_ok", "", ""},
		{"GET", "/api/portal/x/42/more", "job_ok", "", ""},
		{"GET", "/api/portal/%78", "job_ok", "", ""},
		{"GET", "/api/portal/other", "job_ok", "", ""},
		{"GET", "/api/portal/x", "job_ok", "signed-in", "dana"},
		{"GET", "/api/portal/x", "job_ok", "stale", ""},
		{"GET", "/api/portal/x", "", "", ""},
	} {
		r := httptest.NewRequest(c.method, c.path, nil)
		if c.pass != "" {
			r.AddCookie(&http.Cookie{Name: "itp_job_pass", Value: c.pass})
		}
		if c.signIn != "" {
			r.AddCookie(&http.Cookie{Name: "itp_employee_session", Value: c.signIn})
		}
		as, job = "", false
		h.ServeHTTP(httptest.NewRecorder(), r)
		if as != c.want || job != (c.want == "sam") {
			t.Errorf("%s %s (%s, %s): read as %q, job %v", c.method, c.path, c.pass, c.signIn, as, job)
		}
	}
}
