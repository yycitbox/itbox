package auth

import (
	"context"
	"log"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// A job pass lets the AI assistant's scheduled jobs read as the person who
// asked for them. It is not a sign-in: it works only on the reading pages this
// module lists, with GET. The platform gives passes out (see its jobpass
// package). The same file is in every module a job may read.

type jobKey struct{}

// IsJob says whether this request is a scheduled job, not the person.
func IsJob(ctx context.Context) bool {
	_, ok := ctx.Value(jobKey{}).(string)
	return ok
}

// Jobs opens the listed pages to a job pass. {id} in a page stands for a
// number.
func Jobs(db *pgxpool.Pool, reads []string, next http.Handler) http.Handler {
	var pages []string
	for _, p := range reads {
		pages = append(pages, strings.ReplaceAll(regexp.QuoteMeta(p), `\{id\}`, `[0-9]+`))
	}
	listed := regexp.MustCompile(`^(?:` + strings.Join(pages, "|") + `)$`)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pass, err := r.Cookie("itp_job_pass")
		_, signedIn := r.Cookie("itp_employee_session")
		// RawPath is set when the path was written some unusual way.
		if err == nil && signedIn != nil && r.Method == http.MethodGet && r.URL.RawPath == "" && listed.MatchString(r.URL.Path) {
			var name string
			if err := db.QueryRow(r.Context(), `SELECT COALESCE((SELECT * FROM itp_job_username($1)), '')`, pass.Value).Scan(&name); err != nil {
				log.Printf("jobs: check a pass: %v", err)
			} else if name != "" {
				r = r.Clone(context.WithValue(r.Context(), jobKey{}, name))
				// So the pages' own sign-in check is reached; it finds the
				// name above, not this cookie.
				r.AddCookie(&http.Cookie{Name: "itp_employee_session", Value: "job"})
			}
		}
		next.ServeHTTP(w, r)
	})
}
