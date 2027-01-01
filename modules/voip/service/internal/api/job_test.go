package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"it-platform/voip/internal/ami"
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

func TestAJobReadsPhoneNumbersButNoPassword(t *testing.T) {
	db := jobSchema(t, "vj")
	if _, err := db.Exec(t.Context(), `INSERT INTO voip_extensions (number, name, username, password) VALUES ('101', 'Ann', 'ann', 'sip-secret')`); err != nil {
		t.Fatal(err)
	}
	// No phone server is listening: the address is simply left empty.
	h := NewRouter(&Server{DB: readOnly(t, db), AMI: &ami.Client{Addr: "127.0.0.1:1"}})
	for _, path := range []string{"/api/portal/voip/directory", "/api/portal/voip/me"} {
		r := httptest.NewRequest("GET", path, nil)
		r.AddCookie(&http.Cookie{Name: "itp_job_pass", Value: "job_ann"})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "101") || strings.Contains(w.Body.String(), "sip-secret") {
			t.Error(path, w.Code, w.Body)
		}
	}
	// An empty body is turned away first; either way nothing is saved.
	if code := jobAsks(h, "PUT", "/api/portal/voip/me/settings"); code < 400 || code >= 500 {
		t.Error("settings", code)
	}
}
