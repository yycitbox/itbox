// Package sweep scans what reached the file share without being checked on the
// way in: while the engine was down or starting, or past the upload timeout.
package sweep

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"

	"it-platform/antivirus/internal/scan"
	"it-platform/antivirus/internal/store"
)

const (
	every = 10 * time.Minute
	// Looked at again, in case a clock or a slow write hid a change.
	overlap = time.Minute
	// A file the engine died on this often is left alone.
	maxStrikes = 2
)

var errUnavailable = errors.New("the scanner engine is not answering")

type Sweeper struct {
	Share   *os.Root
	Scanner *scan.Scanner
	Store   *store.Store
	mu      sync.Mutex
}

func (s *Sweeper) Run(ctx context.Context) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if err := s.Once(ctx); err != nil && ctx.Err() == nil {
			log.Printf("sweep: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// Once scans the files changed since the last sweep that finished. The first
// call only records where to start.
func (s *Sweeper) Once(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	start := time.Now()
	var saved string
	err := s.Store.DB.QueryRow(ctx, `SELECT value FROM av_settings WHERE key = 'sweep_mark'`).Scan(&saved)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.save(ctx, start)
	}
	if err != nil {
		return err
	}
	mark, err := time.Parse(time.RFC3339Nano, saved)
	if err != nil {
		return s.save(ctx, start)
	}
	if err := s.walk(ctx, ".", mark.Add(-overlap)); err != nil {
		return err
	}
	return s.save(ctx, start)
}

// walk goes through one folder. It reads folders itself: io/fs refuses names
// that are not valid text, and one such name would stop every sweep.
func (s *Sweeper) walk(ctx context.Context, dir string, since time.Time) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var entries []os.DirEntry
	d, err := s.Share.Open(dir)
	if err == nil {
		entries, err = d.ReadDir(-1)
		d.Close()
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) { // not: removed while we were walking
		if err := s.once(ctx, "/"+strings.TrimPrefix(dir, "."), "folder could not be read"); err != nil {
			return err
		}
	}
	slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	for _, e := range entries {
		name := path.Join(dir, e.Name())
		// Links are never followed; .itbox- names are uploads in progress.
		switch {
		case e.IsDir():
			if err := s.walk(ctx, name, since); err != nil {
				return err
			}
		case e.Type().IsRegular() && !strings.HasPrefix(e.Name(), ".itbox-"):
			info, err := s.Share.Lstat(name)
			if err != nil || !changed(info, since) {
				continue
			}
			if err := s.file(ctx, name, info); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Sweeper) save(ctx context.Context, mark time.Time) error {
	_, err := s.Store.DB.Exec(ctx, `INSERT INTO av_settings (key, value) VALUES ('sweep_mark', $1)
		ON CONFLICT (key) DO UPDATE SET value = $1`, mark.UTC().Format(time.RFC3339Nano))
	return err
}

// changed is by ctime, which a program copying an old file can't set back.
func changed(info fs.FileInfo, since time.Time) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return !ok || time.Unix(st.Ctim.Unix()).After(since)
}

// file scans one file. An error stops the sweep, to be tried again.
func (s *Sweeper) file(ctx context.Context, name string, seen fs.FileInfo) error {
	path := "/" + name
	if seen.Size() > s.Scanner.Limit {
		return s.skipped(ctx, path, "too large to scan", seen)
	}
	key, stamp := "strike:"+strings.ToValidUTF8(path, "\uFFFD"), fmt.Sprintf("%d:%d", seen.Size(), seen.ModTime().UnixNano())
	strikes, err := s.strikes(ctx, key, stamp)
	if err != nil {
		return err
	}
	if strikes >= maxStrikes {
		return s.skipped(ctx, path, "the engine stops when it scans this file", seen)
	}
	// Only a file given to a working engine can be blamed for stopping it.
	if !s.alive(ctx) {
		return errUnavailable
	}
	f, err := s.Share.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return s.skipped(ctx, path, "could not be read", seen)
	}
	defer f.Close()
	source := scan.Source{Kind: "sweep", Path: path}
	v := s.Scanner.Check(ctx, source, f)
	// The engine answering means the trouble is this file: once more, and if it
	// fails again leave it, or every file after it would wait for ever.
	if v.Reason == "unavailable" && s.alive(ctx) {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return s.skipped(ctx, path, "could not be read", seen)
		}
		if v = s.Scanner.Check(ctx, source, f); v.Reason == "unavailable" && s.alive(ctx) {
			return s.skipped(ctx, path, "the engine could not finish it", seen)
		}
	}
	if v.Reason == "unavailable" {
		if !s.alive(ctx) {
			if _, err := s.Store.DB.Exec(ctx, `INSERT INTO av_settings (key, value) VALUES ($1, $2)
				ON CONFLICT (key) DO UPDATE SET value = $2`, key, fmt.Sprintf("%s %d", stamp, strikes+1)); err != nil {
				return err
			}
		}
		return errUnavailable
	}
	if strikes > 0 {
		if _, err := s.Store.DB.Exec(ctx, `DELETE FROM av_settings WHERE key = $1`, key); err != nil {
			return err
		}
	}
	switch {
	case v.Verdict == "clean":
		return nil
	case v.Verdict == "infected" && !v.Kept:
		return fmt.Errorf("%s is infected and no copy could be kept, so it was left in place", path)
	case v.Verdict == "infected":
		now, err := s.Share.Lstat(name)
		// Written again since: the new content is the next sweep's to judge.
		if err != nil || !os.SameFile(now, seen) || now.Size() != seen.Size() || !now.ModTime().Equal(seen.ModTime()) {
			return nil
		}
		return s.Share.Remove(name)
	case v.Reason == "too_big":
		return s.skipped(ctx, path, "too large to scan", seen)
	default:
		return s.skipped(ctx, path, "the engine could not read it", seen)
	}
}

func (s *Sweeper) alive(ctx context.Context) bool {
	v, err := s.Scanner.Engine.Version(ctx)
	return err == nil && !v.Definitions.IsZero()
}

// strikes is how often the engine has died on this version of a file.
func (s *Sweeper) strikes(ctx context.Context, key, stamp string) (int, error) {
	var value string
	err := s.Store.DB.QueryRow(ctx, `SELECT value FROM av_settings WHERE key = $1`, key).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	was, n, _ := strings.Cut(value, " ")
	if was != stamp {
		return 0, nil
	}
	return strconv.Atoi(n)
}

// skipped records a file that stays unscanned, once for each version of it.
func (s *Sweeper) skipped(ctx context.Context, path, why string, info fs.FileInfo) error {
	return s.once(ctx, path, fmt.Sprintf("%s (%d bytes, %s)", why, info.Size(), info.ModTime().UTC().Format(time.RFC3339)))
}

func (s *Sweeper) once(ctx context.Context, path, detail string) error {
	path = strings.ToValidUTF8(path, "\uFFFD")
	var done bool
	if err := s.Store.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM av_events WHERE kind = 'skipped' AND path = $1 AND detail = $2)`, path, detail).Scan(&done); err != nil || done {
		return err
	}
	return s.Store.Record(ctx, store.Event{Kind: "skipped", Path: path, Detail: detail})
}
