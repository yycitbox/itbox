// Package store keeps what the scanner found: the quarantined copies, the
// files an admin allowed and the event log.
package store

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultCap = 2 << 30
	keepCopies = 30 * 24 * time.Hour
	keepEvents = 365 * 24 * time.Hour
)

var (
	ErrExists = errors.New("a file with that name is already there")
	ErrGone   = errors.New("the quarantined copy is no longer on this server")
)

type Item struct {
	ID     int64     `json:"id"`
	SHA256 string    `json:"-"`
	Threat string    `json:"threat"`
	Source string    `json:"source"`
	Path   string    `json:"path"`
	User   string    `json:"user"`
	File   string    `json:"-"`
	Size   int64     `json:"size"`
	At     time.Time `json:"at"`
}

type Event struct {
	ID     int64     `json:"-"`
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`
	Path   string    `json:"path"`
	User   string    `json:"user"`
	Threat string    `json:"threat"`
	Detail string    `json:"detail"`
}

type Store struct {
	DB     *pgxpool.Pool
	Dir    string
	Cap    int64 // 0 = 2 GB
	Notify func(text string)
}

// Announce tells the admin about a detection.
func (s *Store) Announce(it Item) {
	if s.Notify == nil {
		return
	}
	who := ""
	if it.User != "" {
		who = " (" + it.User + ")"
	}
	what := "Blocked an upload of"
	if it.Source == "sweep" {
		what = "Found on the file share:"
	}
	s.Notify(fmt.Sprintf("%s %s%s: virus %s", what, it.Path, who, it.Threat))
}

// Keep moves tmp into quarantine.
func (s *Store) Keep(ctx context.Context, it Item, tmp string) error {
	it.File = rand.Text()
	kept := filepath.Join(s.Dir, it.File)
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, kept); err != nil {
		return err
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO av_quarantine (sha256, threat, source, path, username, size, file)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`, it.SHA256, it.Threat, it.Source, it.Path, it.User, it.Size, it.File); err != nil {
		os.Remove(kept)
		return err
	}
	if err := s.Record(ctx, Event{Kind: "infected", Path: it.Path, User: it.User, Threat: it.Threat, Detail: it.Source}); err != nil {
		return err
	}
	s.Announce(it)
	return s.trim(ctx)
}

const columns = `id, sha256, threat, source, path, username, file, size, created_at`

func scanItem(row pgx.CollectableRow) (it Item, err error) {
	err = row.Scan(&it.ID, &it.SHA256, &it.Threat, &it.Source, &it.Path, &it.User, &it.File, &it.Size, &it.At)
	return it, err
}

func (s *Store) items(ctx context.Context, where string, args ...any) ([]Item, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+columns+` FROM av_quarantine `+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanItem)
}

// List is newest first.
func (s *Store) List(ctx context.Context) ([]Item, error) {
	return s.items(ctx, `ORDER BY id DESC`)
}

func (s *Store) one(ctx context.Context, id int64) (Item, error) {
	items, err := s.items(ctx, `WHERE id = $1`, id)
	if err != nil {
		return Item{}, err
	}
	if len(items) == 0 {
		return Item{}, ErrGone
	}
	return items[0], nil
}

func (s *Store) drop(ctx context.Context, it Item) error {
	if err := os.Remove(filepath.Join(s.Dir, it.File)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	_, err := s.DB.Exec(ctx, `DELETE FROM av_quarantine WHERE id = $1`, it.ID)
	return err
}

func (s *Store) Delete(ctx context.Context, id int64, who string) error {
	it, err := s.one(ctx, id)
	if err != nil {
		return err
	}
	if err := s.drop(ctx, it); err != nil {
		return err
	}
	return s.Record(ctx, Event{Kind: "deleted", Path: it.Path, User: who, Threat: it.Threat})
}

// Restore puts a quarantined file back where it was meant to be, and allows
// that content from then on. It never overwrites, and os.Root keeps every step
// inside the share.
func (s *Store) Restore(ctx context.Context, id int64, share *os.Root, who string) error {
	it, err := s.one(ctx, id)
	if err != nil {
		return err
	}
	from, err := os.Open(filepath.Join(s.Dir, it.File))
	if errors.Is(err, fs.ErrNotExist) {
		return ErrGone
	}
	if err != nil {
		return err
	}
	defer from.Close()

	name := strings.TrimPrefix(path.Clean("/"+it.Path), "/")
	if err := share.MkdirAll(path.Dir(name), 0o755); err != nil {
		return err
	}
	if _, err := share.Lstat(name); err == nil {
		return ErrExists
	}
	// Written under a name the sweep ignores, and given its own only once the
	// content is allowed.
	tmp := path.Join(path.Dir(name), ".itbox-restore-"+rand.Text())
	to, err := share.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	defer share.Remove(tmp)
	_, err = io.Copy(to, from)
	if err = errors.Join(err, to.Sync(), to.Close()); err != nil {
		return err
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO av_allowed (sha256, added_by) VALUES ($1, $2) ON CONFLICT DO NOTHING`, it.SHA256, who); err != nil {
		return err
	}
	if err := share.Link(tmp, name); errors.Is(err, fs.ErrExist) {
		return ErrExists
	} else if err != nil {
		return err
	}
	if err := s.drop(ctx, it); err != nil {
		return err
	}
	return s.Record(ctx, Event{Kind: "restored", Path: it.Path, User: who, Threat: it.Threat})
}

func (s *Store) Allowed(ctx context.Context, sha256 string) (bool, error) {
	var ok bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM av_allowed WHERE sha256 = $1)`, sha256).Scan(&ok)
	return ok, err
}

func (s *Store) Record(ctx context.Context, e Event) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO av_events (kind, path, username, threat, detail) VALUES ($1,$2,$3,$4,$5)`,
		e.Kind, e.Path, e.User, e.Threat, e.Detail)
	return err
}

// Events is the newest 500.
func (s *Store) Events(ctx context.Context) ([]Event, error) {
	rows, err := s.DB.Query(ctx, `SELECT id, at, kind, path, username, threat, detail FROM av_events ORDER BY id DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Event])
}

// trim removes the oldest copies while there are more than Cap bytes; the
// newest is always kept.
func (s *Store) trim(ctx context.Context) error {
	limit := s.Cap
	if limit == 0 {
		limit = defaultCap
	}
	old, err := s.items(ctx, `WHERE id IN (
		SELECT id FROM (SELECT id, sum(size) OVER (ORDER BY id DESC) AS total, row_number() OVER (ORDER BY id DESC) AS n FROM av_quarantine) q
		WHERE total > $1 AND n > 1)`, limit)
	if err != nil {
		return err
	}
	for _, it := range old {
		if err := s.drop(ctx, it); err != nil {
			return err
		}
	}
	return nil
}

// Purge drops copies older than 30 days and events older than a year.
func (s *Store) Purge(ctx context.Context, now time.Time) error {
	old, err := s.items(ctx, `WHERE created_at < $1`, now.Add(-keepCopies))
	if err != nil {
		return err
	}
	for _, it := range old {
		if err := s.drop(ctx, it); err != nil {
			return err
		}
	}
	_, err = s.DB.Exec(ctx, `DELETE FROM av_events WHERE at < $1`, now.Add(-keepEvents))
	return err
}
