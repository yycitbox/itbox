package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"it-platform/backend/internal/jobpass"
)

// The assistant's scheduled jobs: see internal/jobpass. These are for the AI
// service on the internal network; nginx hides /api/internal/ from outside.

func (s *Server) jobStore() jobpass.Store {
	return jobpass.Store{DB: s.DB, May: func(ctx context.Context, username string) (bool, error) {
		if s.Access == nil {
			return true, nil
		}
		return s.Access.Allowed(ctx, username, "ai-assistant")
	}}
}

func jobError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, jobpass.ErrUnknown):
		status = http.StatusNotFound
	case errors.Is(err, jobpass.ErrEarly):
		status = http.StatusTooEarly
	case errors.Is(err, jobpass.ErrRefused):
		status = http.StatusForbidden
	case errors.Is(err, jobpass.ErrTooMany):
		status = http.StatusTooManyRequests
	default:
		log.Printf("jobs: %v", err)
	}
	w.WriteHeader(status)
}

func jobBody(w http.ResponseWriter, r *http.Request, into any) bool {
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(into) != nil {
		w.WriteHeader(http.StatusBadRequest)
		return false
	}
	return true
}

func jobReply(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(body)
}

func (s *Server) handleJobGrant(w http.ResponseWriter, r *http.Request) {
	users := s.employeesOf(w, r)
	if len(users) == 0 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if s.Access != nil && s.anyRefused(r.Context(), users, "ai-assistant") {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	var in struct {
		RunAt time.Time `json:"run_at"`
		Zone  string    `json:"zone"`
		Daily bool      `json:"daily"`
	}
	if !jobBody(w, r, &in) {
		return
	}
	if _, err := time.LoadLocation(in.Zone); err != nil || in.RunAt.IsZero() {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	id, secret, err := s.jobStore().Create(r.Context(), users[0], in.RunAt, in.Zone, in.Daily)
	if err != nil {
		jobError(w, err)
		return
	}
	jobReply(w, map[string]any{"grant": id, "secret": secret})
}

func (s *Server) handleJobPass(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Secret string `json:"secret"`
	}
	if !jobBody(w, r, &in) {
		return
	}
	id, _ := strconv.ParseInt(chi.URLParam(r, "grant"), 10, 64)
	pass, err := s.jobStore().Exchange(r.Context(), id, in.Secret)
	if err != nil {
		jobError(w, err)
		return
	}
	jobReply(w, pass)
}

func (s *Server) handleJobEnd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Secret string `json:"secret"`
	}
	if !jobBody(w, r, &in) {
		return
	}
	id, _ := strconv.ParseInt(chi.URLParam(r, "grant"), 10, 64)
	if err := s.jobStore().Delete(r.Context(), id, in.Secret); err != nil {
		jobError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
