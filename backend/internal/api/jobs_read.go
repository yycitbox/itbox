package api

import (
	"context"
	"log"
	"net/http"
)

// A job pass (see internal/jobpass) is not a sign-in: it works only here, on
// these pages, which read and change nothing. A page added later is closed to
// it unless it is added to this list.

const jobCookie = "itp_job_pass"

var jobReads = map[string]bool{
	"/api/portal/files":           true,
	"/api/portal/files/search":    true,
	"/api/portal/files/recent":    true,
	"/api/portal/files/download":  true,
	"/api/portal/calendar/events": true,
	"/api/portal/contacts":        true,
	"/api/portal/me":              true,
	"/api/portal/modules":         true,
	"/api/internal/access":        true,
}

type jobUserKey struct{}

// jobUser is whose job pass opened this page, or nobody.
func jobUser(ctx context.Context) string {
	name, _ := ctx.Value(jobUserKey{}).(string)
	return name
}

func (s *Server) jobMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// RawPath is set when the path was written some unusual way.
		if r.Method == http.MethodGet && r.URL.RawPath == "" && jobReads[r.URL.Path] && !hasCookie(w, r, employeeCookie) {
			if c, err := r.Cookie(jobCookie); err == nil && s.DB != nil {
				var name string
				if err := s.DB.QueryRow(r.Context(), `SELECT COALESCE((SELECT * FROM itp_job_username($1)), '')`, c.Value).Scan(&name); err != nil {
					log.Printf("jobs: check a pass: %v", err)
				} else if name != "" {
					r = r.WithContext(context.WithValue(r.Context(), jobUserKey{}, name))
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}
