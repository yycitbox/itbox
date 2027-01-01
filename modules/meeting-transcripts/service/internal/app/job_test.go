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

func TestAJobListsTranscriptsAndChangesNothing(t *testing.T) {
	f := newFixture(t)
	a := &App{DB: readOnly(t, f.a.DB), Spool: f.a.Spool, Engine: f.a.Engine, Groups: f.a.Groups, From: f.a.From}
	h := a.APIHandler()
	if code := jobAsks(h, "GET", "/api/portal/transcripts/list"); code != http.StatusOK {
		t.Error("list", code)
	}
	if code := jobAsks(h, "GET", "/api/portal/transcripts/1"); code != http.StatusUnauthorized {
		t.Error("one", code)
	}
}
