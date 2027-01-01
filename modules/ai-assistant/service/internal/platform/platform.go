// Package platform is what the assistant's checkups and tools share: reading
// the platform's pages with the caller's own session, what is read from them,
// and hiding secrets in it.
package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Role is whose session a request carries. The platform still decides what
// that session may read.
type Role int

const (
	Nobody Role = iota
	Staff
	Admin
)

const (
	adminCookie    = "itp_session"
	employeeCookie = "itp_employee_session"
	// JobCookie carries a scheduled job's read-only pass.
	JobCookie = "itp_job_pass"
	// The health report asks each module in turn, and a dead second server
	// makes every one of its modules wait.
	pageTimeout = 45 * time.Second
	maxPage     = 32 << 20
	maxText     = 1 << 20
)

// Session reads the platform as one person. It can only GET.
type Session struct {
	// Zone is the person's time zone, for what "today" means; nil is the
	// server's.
	Zone *time.Location
	// Digest shortens what one file says; nil gives its beginning.
	Digest func(ctx context.Context, name, text string) (string, error)

	Base string
	// Where the wiki and tasks services are: they are asked directly.
	Wiki, Tasks string
	// And those of the other features read directly.
	Chat, Mail, Transcripts, Phone string
	Role                           Role
	cookie                         *http.Cookie
}

// NewSession takes the session of whoever sent r.
func NewSession(r *http.Request, base string) Session {
	for _, c := range []struct {
		name string
		role Role
	}{{adminCookie, Admin}, {employeeCookie, Staff}, {JobCookie, Staff}} {
		if found, err := r.Cookie(c.name); err == nil {
			return Session{Base: base, Role: c.role, cookie: &http.Cookie{Name: c.name, Value: found.Value}}
		}
	}
	return Session{Base: base, Role: Nobody}
}

// StatusError is a page that answered something other than 200.
type StatusError struct{ Status int }

func (e *StatusError) Error() string { return fmt.Sprintf("answered %d", e.Status) }

func (s Session) get(ctx context.Context, path string, use func(io.Reader) error) error {
	ctx, cancel := context.WithTimeout(ctx, pageTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", s.Base+path, nil)
	if err != nil {
		return err
	}
	if s.cookie != nil {
		req.AddCookie(s.cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return &StatusError{res.StatusCode}
	}
	return use(res.Body)
}

// At is the same person, asking another service.
func (s Session) At(base string) Session {
	s.Base = base
	return s
}

// Allowed asks the platform whether the person's groups have a feature.
func (s Session) Allowed(ctx context.Context, module string) error {
	ctx, cancel := context.WithTimeout(ctx, pageTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", s.Base+"/api/internal/access?by=session&module="+url.QueryEscape(module), nil)
	if err != nil {
		return err
	}
	if s.cookie != nil {
		req.AddCookie(s.cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return &StatusError{res.StatusCode}
	}
	return nil
}

// JSON reads a page into into.
func (s Session) JSON(ctx context.Context, path string, into any) error {
	return s.get(ctx, path, func(body io.Reader) error {
		return json.NewDecoder(io.LimitReader(body, maxPage)).Decode(into)
	})
}

// ErrTooBig means a file is bigger than was asked for.
var ErrTooBig = errors.New("too big")

// Bytes reads a file of at most max bytes.
func (s Session) Bytes(ctx context.Context, path string, max int64) (data []byte, err error) {
	err = s.get(ctx, path, func(body io.Reader) error {
		if data, err = io.ReadAll(io.LimitReader(body, max+1)); err == nil && int64(len(data)) > max {
			return ErrTooBig
		}
		return err
	})
	return data, err
}

// Text reads a plain page, such as a module's log.
func (s Session) Text(ctx context.Context, path string) (string, error) {
	var text []byte
	err := s.get(ctx, path, func(body io.Reader) (err error) {
		text, err = io.ReadAll(io.LimitReader(body, maxText))
		return err
	})
	return string(text), err
}

type User struct {
	Username  string   `json:"username"`
	Name      string   `json:"name"`
	Groups    []string `json:"groups"`
	Disabled  bool     `json:"disabled"`
	Locked    bool     `json:"locked"`
	LastLogin string   `json:"last_login"`
}

type GroupOff struct {
	Group  string `json:"group"`
	Module string `json:"module"`
}

type Module struct {
	ID, Name, Status, Version, Latest string
	Server                            string // a second server's name; empty on the main one
	Offline                           bool   // that server doesn't answer
}

type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type BackupRun struct {
	Kind      string `json:"kind"`
	StartedAt string `json:"started_at"`
	Status    string `json:"status"`
	Error     string `json:"error_message"`
}

type LogLine struct {
	At      string `json:"at"`
	Level   string `json:"level"`
	Source  string `json:"source"`
	Message string `json:"message"`
}

type Update struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
}

// Allowed is the platform's own rule (see its access package): refused only
// when every group the person is in has the module off.
func Allowed(u User, moduleID string, off []GroupOff) bool {
	return len(u.Groups) == 0 || slices.ContainsFunc(u.Groups, func(g string) bool {
		return !slices.Contains(off, GroupOff{Group: g, Module: moduleID})
	})
}

// Words splits text into lower-case words.
func Words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	})
}

// Finding is one stated fact. The pages word it in each language by its code.
type Finding struct {
	Status string            `json:"status"` // ok, problem, unknown, info
	Code   string            `json:"code"`
	Params map[string]string `json:"params,omitempty"`
	Fix    string            `json:"fix,omitempty"` // a code too
}

const (
	StatusOK      = "ok"
	StatusProblem = "problem"
	StatusUnknown = "unknown"
	StatusInfo    = "info" // a record of something past, not a fault now
)

// ModulesPage is /api/modules.
type ModulesPage struct {
	Catalog []struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"catalog"`
	Statuses []struct {
		ModuleID string `json:"module_id"`
		Status   string `json:"status"`
		Server   string `json:"server"`
		Offline  bool   `json:"server_offline"`
	} `json:"statuses"`
	Updates map[string]struct {
		Latest string `json:"latest_version"`
	} `json:"updates"`
}

// List is every module in the catalog, with how it stands here.
func (p ModulesPage) List() []Module {
	var list []Module
	for _, m := range p.Catalog {
		one := Module{ID: m.ID, Name: m.Name, Version: m.Version, Status: "not_installed", Latest: p.Updates[m.ID].Latest}
		for _, st := range p.Statuses {
			if st.ModuleID == m.ID {
				one.Status, one.Server, one.Offline = st.Status, st.Server, st.Offline
			}
		}
		list = append(list, one)
	}
	return list
}
