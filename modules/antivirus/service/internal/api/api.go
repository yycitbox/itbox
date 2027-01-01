// Package api is the admin's side of the module, plus the /scan route the file
// share calls.
package api

import (
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"it-platform/antivirus/internal/auth"
	"it-platform/antivirus/internal/dbx"
	"it-platform/antivirus/internal/scan"
	"it-platform/antivirus/internal/store"
	"it-platform/antivirus/internal/watch"
)

const prefix = "/api/antivirus"

type App struct {
	DB      *pgxpool.Pool
	Store   *store.Store
	Watcher *watch.Watcher
	Share   *os.Root
	Scanner *scan.Scanner
}

var errNoContent = errors.New("done")

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	// Not published through nginx: only containers on the internal network
	// reach it.
	mux.HandleFunc("POST /scan", a.Scanner.Handler())
	mux.HandleFunc("GET "+prefix+"/status", a.admin(func(*http.Request, string) (any, error) {
		return a.Watcher.Status(), nil
	}))
	mux.HandleFunc("GET "+prefix+"/quarantine", a.admin(func(r *http.Request, _ string) (any, error) {
		items, err := a.Store.List(r.Context())
		return map[string]any{"items": append([]store.Item{}, items...)}, err
	}))
	mux.HandleFunc("GET "+prefix+"/events", a.admin(func(r *http.Request, _ string) (any, error) {
		events, err := a.Store.Events(r.Context())
		return map[string]any{"events": append([]store.Event{}, events...)}, err
	}))
	mux.HandleFunc("POST "+prefix+"/quarantine/{id}/restore", a.admin(a.item(func(r *http.Request, id int64, who string) (any, error) {
		path, err := a.Store.Restore(r.Context(), id, a.Share, who)
		return map[string]string{"path": path}, err
	})))
	mux.HandleFunc("DELETE "+prefix+"/quarantine/{id}", a.admin(a.item(func(r *http.Request, id int64, who string) (any, error) {
		if err := a.Store.Delete(r.Context(), id, who); err != nil {
			return nil, err
		}
		return nil, errNoContent
	})))
	return mux
}

func (a *App) item(do func(*http.Request, int64, string) (any, error)) func(*http.Request, string) (any, error) {
	return func(r *http.Request, who string) (any, error) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			return nil, store.ErrGone
		}
		return do(r, id, who)
	}
}

func (a *App) admin(h func(*http.Request, string) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		var token string
		if c, err := r.Cookie("itp_session"); err == nil {
			token = c.Value
		}
		who, err := auth.ValidateAdminSession(r.Context(), a.DB, token)
		if errors.Is(err, auth.ErrInvalidSession) {
			fail(w, http.StatusUnauthorized, "Sign in again.")
			return
		}
		// A form on another page can send this cookie, but not mark itself JSON.
		if err == nil && r.Method == http.MethodPost {
			if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" {
				fail(w, http.StatusUnsupportedMediaType, "That request could not be read.")
				return
			}
		}
		var out any
		if err == nil {
			out, err = h(r, who)
		}
		switch {
		case err == nil:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(out)
		case errors.Is(err, errNoContent):
			w.WriteHeader(http.StatusNoContent)
		case errors.Is(err, store.ErrExists):
			fail(w, http.StatusConflict, "A file with that name is already there.")
		case errors.Is(err, store.ErrGone):
			fail(w, http.StatusGone, "The quarantined copy is no longer on this server.")
		default:
			dbx.SystemLog("error", "%s %s: %v", r.Method, r.URL.Path, err)
			fail(w, http.StatusInternalServerError, "Something went wrong.")
		}
	}
}

func fail(w http.ResponseWriter, status int, detail string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"detail": detail})
}
