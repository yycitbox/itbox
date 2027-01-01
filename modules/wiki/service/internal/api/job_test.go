package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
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

// jobSchema is a database holding only what this module and the platform's
// pass check need.
func jobSchema(t *testing.T, prefix string) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := t.Context()
	schema := fmt.Sprintf("%s%d", prefix, time.Now().UnixNano())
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
	if _, err := owner.Exec(ctx, "CREATE SCHEMA "+schema+"; SET search_path = "+schema+`;
		CREATE FUNCTION itp_job_username(t text) RETURNS SETOF text LANGUAGE sql AS
			$$ SELECT 'ann'::text WHERE t = 'job_ann' $$`); err != nil {
		t.Fatal(err)
	}
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	files, _ := filepath.Glob("../dbx/migrations/*.sql")
	for _, f := range files {
		sql, _ := os.ReadFile(f)
		if _, err := db.Exec(ctx, string(sql)); err != nil {
			t.Fatal(f, err)
		}
	}
	return db
}

func TestAJobReadsTheWikiAndChangesNothing(t *testing.T) {
	db := jobSchema(t, "wj")
	h := NewRouter(&Server{DB: readOnly(t, db)})
	for _, path := range []string{"/api/portal/wiki/pages", "/api/portal/wiki/passages?q=leave"} {
		if code := jobAsks(h, "GET", path); code != http.StatusOK {
			t.Error(path, code)
		}
	}
	for _, c := range [][2]string{{"GET", "/api/portal/wiki/search?q=leave"}, {"GET", "/api/portal/wiki/recent"}} {
		if code := jobAsks(h, c[0], c[1]); code != http.StatusUnauthorized {
			t.Error(c, code)
		}
	}
}
