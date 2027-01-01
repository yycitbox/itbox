// Package chats keeps what people asked the assistant and what it answered.
//
// A chat belongs to one owner, 'staff:<username>' or 'admin:<email>', and
// every read and change is made for an owner: another person's chat and a
// missing one look the same.
package chats

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"it-platform/ai/internal/platform"
	"it-platform/ai/internal/think"
)

const (
	Working = "working"
	Done    = "done"
	Stopped = "stopped"
	Failed  = "error"
)

const (
	maxTitle = 60
	maxFact  = 300 // as much of a fact as the screen shows
	earlier  = 6   // messages given back as the chat so far
	page     = 50
)

var ErrNotFound = errors.New("no such chat")

type Store struct{ DB *pgxpool.Pool }

type Chat struct {
	ID      int64     `json:"id"`
	Title   string    `json:"title"`
	File    string    `json:"file,omitempty"`
	Updated time.Time `json:"updated"`
	Unseen  bool      `json:"unseen,omitempty"` // an answer its owner has not opened
}

// Detail is what was looked at and shown with an answer.
type Detail struct {
	Steps []string     `json:"steps,omitempty"`
	Facts []think.Fact `json:"facts,omitempty"`
	// The administrator's page also keeps what the quick check found, or the
	// whole of a check.
	Quick     []platform.Finding `json:"quick,omitempty"`
	Check     json.RawMessage    `json:"check,omitempty"`
	Sources   json.RawMessage    `json:"sources,omitempty"`
	Passages  json.RawMessage    `json:"passages,omitempty"`
	Partial   bool               `json:"partial,omitempty"`
	Unchecked bool               `json:"unchecked,omitempty"`
	General   bool               `json:"general,omitempty"`
	Code      string             `json:"code,omitempty"` // no_facts, model or timeout
	Card      string             `json:"card,omitempty"` // contact, event, task, wiki or job
	Job       *JobNote           `json:"job,omitempty"`
	Web       *WebNote           `json:"web,omitempty"`
	Files     json.RawMessage    `json:"files,omitempty"` // files shown to be downloaded
}

// WebNote is what was searched for on the web, and the pages found.
type WebNote struct {
	Query   string      `json:"query"`
	Sources []WebSource `json:"sources,omitempty"`
}

type WebSource struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

// JobNote is when a job asked for in this message runs.
type JobNote struct {
	RunAt time.Time `json:"run_at"`
	Daily bool      `json:"daily,omitempty"`
}

type Message struct {
	ID       int64     `json:"id"`
	Question string    `json:"question"`
	Answer   string    `json:"answer"`
	Detail   Detail    `json:"detail"`
	State    string    `json:"state"`
	Created  time.Time `json:"created"`
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// Trim cuts what a finding quotes to as much as the screen shows, so that whole
// pages and files are not copied into a chat.
func Trim(f platform.Finding) platform.Finding {
	if f.Params == nil {
		return f
	}
	params := map[string]string{}
	for k, v := range f.Params {
		params[k] = cut(v, maxFact)
	}
	f.Params = params
	return f
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

const chatColumns = `id, title, file, updated_at, unseen`

func messages(ctx context.Context, q querier, chat int64, last int) ([]Message, error) {
	var limit any // NULL: all of them
	if last > 0 {
		limit = last
	}
	rows, err := q.Query(ctx, `SELECT id, question, answer, detail, state, created_at
		FROM ai_messages WHERE chat_id = $1 ORDER BY id DESC LIMIT $2`, chat, limit)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Message])
	slices.Reverse(all)
	return all, err
}

// Start saves a question, in a new chat when chat is 0, and gives the chat,
// the new message's number and what was said before.
func (s Store) Start(ctx context.Context, owner string, chat int64, file, question string) (c Chat, message int64, before []Message, err error) {
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var row pgx.Row
		if chat == 0 {
			row = tx.QueryRow(ctx, `INSERT INTO ai_chats (owner, title, file) VALUES ($1, $2, $3) RETURNING `+chatColumns,
				owner, cut(question, maxTitle), file)
		} else {
			row = tx.QueryRow(ctx, `UPDATE ai_chats SET updated_at = now() WHERE id = $1 AND owner = $2 RETURNING `+chatColumns, chat, owner)
		}
		if err := row.Scan(&c.ID, &c.Title, &c.File, &c.Updated, &c.Unseen); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if before, err = messages(ctx, tx, c.ID, earlier); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO ai_messages (chat_id, question) VALUES ($1, $2) RETURNING id`, c.ID, question).Scan(&message)
	})
	return c, message, before, err
}

// Finish saves what was answered. A chat deleted meanwhile stays deleted.
func (s Store) Finish(ctx context.Context, message int64, answer string, d Detail, state string) error {
	d.Facts = slices.Clone(d.Facts)
	for i := range d.Facts {
		d.Facts[i].Finding = Trim(d.Facts[i].Finding)
	}
	d.Quick = slices.Clone(d.Quick)
	for i := range d.Quick {
		d.Quick[i] = Trim(d.Quick[i])
	}
	detail, err := json.Marshal(d)
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(ctx, `WITH m AS (
			UPDATE ai_messages SET answer = $2, detail = $3, state = $4 WHERE id = $1 RETURNING chat_id
		) UPDATE ai_chats SET updated_at = now() WHERE id IN (SELECT chat_id FROM m)`, message, answer, detail, state)
	return err
}

// Drop takes back a question that got no answer, and its chat if that leaves it
// with nothing.
func (s Store) Drop(ctx context.Context, message int64) error {
	_, err := s.DB.Exec(ctx, `WITH m AS (
			DELETE FROM ai_messages WHERE id = $1 RETURNING chat_id
		) DELETE FROM ai_chats c USING m WHERE c.id = m.chat_id
			AND NOT EXISTS (SELECT 1 FROM ai_messages o WHERE o.chat_id = c.id AND o.id <> $1)`, message)
	return err
}

// List gives a page of an owner's chats, the last used first.
func (s Store) List(ctx context.Context, owner string, offset int) ([]Chat, bool, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+chatColumns+` FROM ai_chats WHERE owner = $1
		ORDER BY updated_at DESC, id DESC LIMIT $2 OFFSET $3`, owner, page+1, max(offset, 0))
	if err != nil {
		return nil, false, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Chat])
	if err != nil || len(all) <= page {
		return all, false, err
	}
	return all[:page], true, nil
}

func (s Store) Get(ctx context.Context, owner string, chat int64) (Chat, []Message, error) {
	c, all, err := s.Read(ctx, owner, chat)
	if err == nil && c.Unseen {
		if _, err = s.DB.Exec(ctx, `UPDATE ai_chats SET unseen = false WHERE id = $1`, c.ID); err == nil {
			c.Unseen = false
		}
	}
	return c, all, err
}

// Read is Get for the assistant's own use: a new answer stays marked, as the
// person has not been shown it.
func (s Store) Read(ctx context.Context, owner string, chat int64) (Chat, []Message, error) {
	var c Chat
	err := s.DB.QueryRow(ctx, `SELECT `+chatColumns+` FROM ai_chats WHERE id = $1 AND owner = $2`, chat, owner).
		Scan(&c.ID, &c.Title, &c.File, &c.Updated, &c.Unseen)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, nil, ErrNotFound
	}
	if err != nil {
		return c, nil, err
	}
	all, err := messages(ctx, s.DB, c.ID, 0)
	return c, all, err
}

func (s Store) Rename(ctx context.Context, owner string, chat int64, title string) error {
	return s.one(ctx, `UPDATE ai_chats SET title = $3 WHERE id = $1 AND owner = $2`, chat, owner, cut(title, maxTitle))
}

func (s Store) Delete(ctx context.Context, owner string, chat int64) error {
	return s.one(ctx, `DELETE FROM ai_chats WHERE id = $1 AND owner = $2`, chat, owner)
}

// one runs a change to an owner's own chat.
func (s Store) one(ctx context.Context, sql string, args ...any) error {
	done, err := s.DB.Exec(ctx, sql, args...)
	if err == nil && done.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// Mark says a chat has an answer its owner has not opened.
func (s Store) Mark(ctx context.Context, chat int64) error {
	_, err := s.DB.Exec(ctx, `UPDATE ai_chats SET unseen = true, updated_at = now() WHERE id = $1`, chat)
	return err
}

// Recover marks answers cut off by a restart as stopped.
func (s Store) Recover(ctx context.Context) error {
	_, err := s.DB.Exec(ctx, `UPDATE ai_messages SET state = $1 WHERE state = $2`, Stopped, Working)
	return err
}
