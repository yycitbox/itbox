package app

import (
	"net/http"
	"net/http/httptest"
	"strconv"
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

func TestAJobReadsMailAndChangesNothing(t *testing.T) {
	f, acc := connected(t)
	f.mail.deliver(t, "ann@acme.test", "INBOX", letter("Invoice", "Total due"))
	f.sync(acc)
	inbox := strconv.FormatInt(f.folder(acc, "INBOX"), 10)
	// Not a copy of f.a: it holds a lock.
	a := &App{DB: readOnly(t, f.a.DB), Box: f.a.Box, Dir: f.a.Dir, Mail: f.a.Mail, People: f.a.People, API: f.a.API}
	h := a.Handler()
	account := strconv.FormatInt(acc, 10)
	// Opening a message reads it from the local copy and marks nothing.
	message := "/api/portal/email/messages/" + strconv.FormatInt(f.in(acc, "INBOX")[0].ID, 10)
	for _, path := range []string{"/api/portal/email/setup", "/api/portal/email/accounts/" + account + "/folders",
		"/api/portal/email/messages?q=invoice", "/api/portal/email/messages?folder=" + inbox, message} {
		if code := jobAsks(h, "GET", path); code != http.StatusOK {
			t.Error(path, code)
		}
	}
	for _, c := range [][2]string{{"POST", "/api/portal/email/send"}, {"POST", "/api/portal/email/accounts/" + account + "/sync"},
		{"DELETE", "/api/portal/email/accounts/" + account}, {"PATCH", message}, {"DELETE", message}} {
		if code := jobAsks(h, c[0], c[1]); code != http.StatusUnauthorized {
			t.Error(c, code)
		}
	}
}
