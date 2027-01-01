// Package jobpass keeps the assistant's scheduled jobs allowed to read as the
// person who asked for them, and nothing more.
package jobpass

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Life is how long one pass works: a run stops after 30 minutes.
const Life = 35 * time.Minute

// MaxWaiting is how many grants still to be used one person may have.
const MaxWaiting = 10

var (
	ErrUnknown = errors.New("no such job")
	ErrEarly   = errors.New("not due yet")
	ErrRefused = errors.New("no access to the assistant")
	ErrTooMany = errors.New("too many jobs")
)

// Next is when a daily job runs after the one due: the same clock time in the
// person's zone, on the first day that is still ahead.
func Next(due, now time.Time, zone string, daily bool) (time.Time, bool) {
	if !daily {
		return time.Time{}, false
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	start := due.In(loc)
	for days := 1; ; days++ {
		next := time.Date(start.Year(), start.Month(), start.Day()+days, start.Hour(), start.Minute(), 0, 0, loc)
		if next.After(now) {
			return next, true
		}
	}
}

// Store is the grants and passes. May says whether a person's groups allow the
// assistant.
type Store struct {
	DB  *pgxpool.Pool
	May func(ctx context.Context, username string) (bool, error)
}

func hashed(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func token() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Create records that username asked for a job and returns its secret.
func (s Store) Create(ctx context.Context, username string, runAt time.Time, zone string, daily bool) (int64, string, error) {
	username = strings.ToLower(username)
	secret, err := token()
	if err != nil {
		return 0, "", err
	}
	var id int64
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// One at a time for a person, so the limit holds.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 143))`, username); err != nil {
			return err
		}
		// Used one-time grants whose pass has run out are of no more use.
		if _, err := tx.Exec(ctx, `DELETE FROM job_grants g WHERE g.next_run IS NULL
			AND NOT EXISTS (SELECT FROM job_passes p WHERE p.grant_id = g.id AND p.expires_at > now())`); err != nil {
			return err
		}
		var waiting int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM job_grants WHERE username = $1 AND next_run IS NOT NULL`, username).Scan(&waiting); err != nil {
			return err
		}
		if waiting >= MaxWaiting {
			return ErrTooMany
		}
		return tx.QueryRow(ctx, `INSERT INTO job_grants (username, secret_hash, next_run, zone, daily)
			VALUES ($1, $2, $3, $4, $5) RETURNING id`, username, hashed(secret), runAt, zone, daily).Scan(&id)
	})
	return id, secret, err
}

// Pass is what a due job gets.
type Pass struct {
	Pass     string     `json:"pass"`
	Username string     `json:"username"`
	NextRun  *time.Time `json:"next_run,omitempty"`
}

// Exchange gives a due grant a pass for this run.
func (s Store) Exchange(ctx context.Context, id int64, secret string) (Pass, error) {
	var out Pass
	made, err := token()
	if err != nil {
		return out, err
	}
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var due *time.Time
		var zone string
		var daily bool
		err := tx.QueryRow(ctx, `SELECT username, next_run, zone, daily FROM job_grants g WHERE id = $1 AND secret_hash = $2
			AND NOT EXISTS (SELECT FROM disabled_users d WHERE lower(d.username) = g.username) FOR UPDATE`,
			id, hashed(secret)).Scan(&out.Username, &due, &zone, &daily)
		allowed := false
		var asking error
		if err == nil && due != nil {
			allowed, asking = s.May(ctx, out.Username)
		}
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrUnknown
		case err != nil:
			return err
		case due == nil:
			return ErrUnknown // used
		case !allowed && asking != nil:
			return asking // not a refusal: the grant stays
		case !allowed:
			return ErrRefused
		case due.After(time.Now()):
			return ErrEarly
		}
		if next, ok := Next(*due, time.Now(), zone, daily); ok {
			out.NextRun = &next
		}
		if _, err := tx.Exec(ctx, `UPDATE job_grants SET next_run = $2 WHERE id = $1`, id, out.NextRun); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM job_passes WHERE expires_at <= now()`); err != nil {
			return err
		}
		// The prefix tells a pass from a sign-in in a log or a bug report.
		out.Pass = "job_" + made
		_, err = tx.Exec(ctx, `INSERT INTO job_passes (token_hash, grant_id, username, expires_at) VALUES ($1, $2, $3, $4)`,
			hashed(out.Pass), id, out.Username, time.Now().Add(Life))
		return err
	})
	return out, err
}

// Delete ends a grant and its pass. A wrong secret ends nothing.
func (s Store) Delete(ctx context.Context, id int64, secret string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM job_grants WHERE id = $1 AND secret_hash = $2`, id, hashed(secret))
	return err
}
