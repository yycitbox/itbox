// Package jobs keeps what staff asked the assistant to do later.
//
// Like a chat, a job belongs to one owner, and another person's job and a
// missing one look the same.
package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"it-platform/ai/internal/chats"
)

const (
	Waiting = "waiting"
	Working = "working"
	Done    = "done"
	Stopped = "stopped"
	Failed  = "error"
)

// MaxWaiting is how many jobs one person may have that are still to run.
const MaxWaiting = 10

var ErrTooMany = errors.New("too many jobs")

type Store struct{ DB *pgxpool.Pool }

type Job struct {
	ID      int64      `json:"id"`
	Owner   string     `json:"-"`
	Chat    int64      `json:"chat"`
	Task    string     `json:"task"`
	NextRun time.Time  `json:"next_run"`
	Zone    string     `json:"zone"`
	Daily   bool       `json:"daily"`
	Grant   int64      `json:"-"`
	Secret  string     `json:"-"`
	State   string     `json:"state"`
	Error   string     `json:"error,omitempty"`
	LastRun *time.Time `json:"last_run,omitempty"`
}

const columns = `id, owner, chat_id, task, next_run, zone, daily, grant_id, secret, state, error, last_run`

func scan(row pgx.Row) (Job, error) {
	var j Job
	err := row.Scan(&j.ID, &j.Owner, &j.Chat, &j.Task, &j.NextRun, &j.Zone, &j.Daily, &j.Grant, &j.Secret, &j.State, &j.Error, &j.LastRun)
	if errors.Is(err, pgx.ErrNoRows) {
		err = chats.ErrNotFound
	}
	return j, err
}

func (s Store) Add(ctx context.Context, j Job) (Job, error) {
	var out Job
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// One at a time for a person, so the limit holds.
		var locked bool
		if err := tx.QueryRow(ctx, `SELECT true FROM pg_advisory_xact_lock(hashtextextended($1, 144))`, j.Owner).Scan(&locked); err != nil {
			return err
		}
		var waiting int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM ai_jobs WHERE owner = $1 AND state IN ('waiting', 'working')`, j.Owner).Scan(&waiting); err != nil {
			return err
		}
		if waiting >= MaxWaiting {
			return ErrTooMany
		}
		var err error
		out, err = scan(tx.QueryRow(ctx, `INSERT INTO ai_jobs (owner, chat_id, task, next_run, zone, daily, grant_id, secret)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING `+columns, j.Owner, j.Chat, j.Task, j.NextRun, j.Zone, j.Daily, j.Grant, j.Secret))
		return err
	})
	return out, err
}

func (s Store) many(ctx context.Context, sql string, args ...any) ([]Job, error) {
	rows, err := s.DB.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Job, error) { return scan(row) })
}

// List gives an owner's jobs: those still to run first, the soonest first.
func (s Store) List(ctx context.Context, owner string) ([]Job, error) {
	return s.many(ctx, `SELECT `+columns+` FROM ai_jobs WHERE owner = $1
		ORDER BY state IN ('waiting', 'working') DESC, next_run, id DESC LIMIT 50`, owner)
}

// OfChat gives the jobs that go when a chat is deleted.
func (s Store) OfChat(ctx context.Context, owner string, chat int64) ([]Job, error) {
	return s.many(ctx, `SELECT `+columns+` FROM ai_jobs WHERE owner = $1 AND chat_id = $2`, owner, chat)
}

// TakeDue takes the job that has waited longest, if one is due, passing over
// those in skip.
func (s Store) TakeDue(ctx context.Context, now time.Time, skip []int64) (Job, bool, error) {
	if skip == nil {
		skip = []int64{} // NULL would match nothing
	}
	j, err := scan(s.DB.QueryRow(ctx, `UPDATE ai_jobs SET state = 'working', passed = false WHERE id = (
			SELECT id FROM ai_jobs WHERE state = 'waiting' AND next_run <= $1 AND NOT (id = ANY($2)) ORDER BY next_run, id LIMIT 1
		) AND state = 'waiting' RETURNING `+columns, now, skip))
	if errors.Is(err, chats.ErrNotFound) {
		return j, false, nil
	}
	return j, err == nil, err
}

// Passed records that this run has its pass: next is when a daily job runs
// again.
func (s Store) Passed(ctx context.Context, id int64, next *time.Time) error {
	_, err := s.DB.Exec(ctx, `UPDATE ai_jobs SET passed = true, next_run = COALESCE($2, next_run) WHERE id = $1`, id, next)
	return err
}

// Finish ends a run, with why it failed if it did. A daily job waits again
// unless it is not to be tried again. A job stopped meanwhile stays stopped.
func (s Store) Finish(ctx context.Context, id int64, code string, again bool) error {
	_, err := s.DB.Exec(ctx, `UPDATE ai_jobs SET error = $2, last_run = now(),
		state = CASE WHEN daily AND $3 THEN 'waiting' WHEN $2 = '' THEN 'done' ELSE 'error' END
		WHERE id = $1 AND state = 'working'`, id, code, again)
	return err
}

func (s Store) Stop(ctx context.Context, owner string, id int64) (Job, error) {
	return scan(s.DB.QueryRow(ctx, `UPDATE ai_jobs SET state = 'stopped' WHERE id = $1 AND owner = $2 RETURNING `+columns, id, owner))
}

func (s Store) Delete(ctx context.Context, owner string, id int64) (Job, error) {
	return scan(s.DB.QueryRow(ctx, `DELETE FROM ai_jobs WHERE id = $1 AND owner = $2 RETURNING `+columns, id, owner))
}

// Working says whether a job is still being run: not stopped or deleted.
func (s Store) Working(ctx context.Context, id int64) bool {
	var yes bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT FROM ai_jobs WHERE id = $1 AND state = 'working')`, id).Scan(&yes)
	return err == nil && yes
}

// Back puts a job that could not start yet back in the queue.
func (s Store) Back(ctx context.Context, id int64) error {
	_, err := s.DB.Exec(ctx, `UPDATE ai_jobs SET state = 'waiting' WHERE id = $1 AND state = 'working'`, id)
	return err
}

// Recover puts right the jobs a restart cut off. A one-time job that already
// had its pass cannot have another, so it says it was interrupted.
func (s Store) Recover(ctx context.Context) error {
	_, err := s.DB.Exec(ctx, `UPDATE ai_jobs SET
		state = CASE WHEN passed AND NOT daily THEN 'error' ELSE 'waiting' END,
		error = CASE WHEN passed AND NOT daily THEN 'interrupted' ELSE error END
		WHERE state = 'working'`)
	return err
}
