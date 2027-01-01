package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"it-platform/antivirus/internal/dbtest"
)

var ctx = context.Background()

func setup(t *testing.T) (*Store, *[]string) {
	var told []string
	return &Store{DB: dbtest.New(t), Dir: t.TempDir(), Notify: func(s string) { told = append(told, s) }}, &told
}

// keep quarantines content as if a scan had just found it.
func keep(t *testing.T, s *Store, path, content string) Item {
	t.Helper()
	tmp := filepath.Join(s.Dir, "tmp")
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	it := Item{SHA256: "hash-" + content, Threat: "Test.Virus", Source: "upload", Path: path, User: "alice", Size: int64(len(content))}
	if err := s.Keep(ctx, it, tmp); err != nil {
		t.Fatal(err)
	}
	items, err := s.List(ctx)
	if err != nil || len(items) == 0 {
		t.Fatalf("list: %v %v", items, err)
	}
	return items[0]
}

func share(t *testing.T) (*os.Root, string) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root, dir
}

func TestKeep(t *testing.T) {
	s, told := setup(t)
	it := keep(t, s, "/alice/a.exe", "bad")
	info, err := os.Stat(filepath.Join(s.Dir, it.File))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("file: %v %v", info, err)
	}
	events, _ := s.Events(ctx)
	if len(events) != 1 || events[0].Kind != "infected" || events[0].Path != "/alice/a.exe" {
		t.Errorf("events: %+v", events)
	}
	if len(*told) != 1 {
		t.Errorf("told: %v", *told)
	}
}

func TestRestore(t *testing.T) {
	s, _ := setup(t)
	root, dir := share(t)
	path := "/alice/new folder/گزارش 100% #2.txt"
	it := keep(t, s, path, "bad")
	if err := s.Restore(ctx, it.ID, root, "admin"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, path)); string(got) != "bad" {
		t.Errorf("restored: %q %v", got, err)
	}
	if ok, err := s.Allowed(ctx, "hash-bad"); !ok || err != nil {
		t.Errorf("allowed: %v %v", ok, err)
	}
	if items, _ := s.List(ctx); len(items) != 0 {
		t.Errorf("still listed: %+v", items)
	}
}

func TestRestoreNeverOverwrites(t *testing.T) {
	s, _ := setup(t)
	root, dir := share(t)
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("newer"), 0o644)
	it := keep(t, s, "/a.txt", "bad")
	if err := s.Restore(ctx, it.ID, root, "admin"); !errors.Is(err, ErrExists) {
		t.Errorf("got %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(got) != "newer" {
		t.Errorf("overwritten: %q", got)
	}
	if ok, _ := s.Allowed(ctx, "hash-bad"); ok {
		t.Error("a failed restore must not allow the file")
	}
	if items, _ := s.List(ctx); len(items) != 1 {
		t.Errorf("items: %+v", items)
	}
}

func TestRestoreWithoutTheCopy(t *testing.T) {
	s, _ := setup(t)
	root, _ := share(t)
	it := keep(t, s, "/a.txt", "bad")
	os.Remove(filepath.Join(s.Dir, it.File))
	if err := s.Restore(ctx, it.ID, root, "admin"); !errors.Is(err, ErrGone) {
		t.Errorf("got %v", err)
	}
	if err := s.Delete(ctx, it.ID, "admin"); err != nil {
		t.Errorf("delete: %v", err)
	}
}

func TestRestoreStaysInTheShare(t *testing.T) {
	s, _ := setup(t)
	root, dir := share(t)
	outside := t.TempDir()
	os.Symlink(outside, filepath.Join(dir, "link"))
	it := keep(t, s, "/link/a.txt", "bad")
	if err := s.Restore(ctx, it.ID, root, "admin"); err == nil {
		t.Error("restored through a link")
	}
	if _, err := os.Stat(filepath.Join(outside, "a.txt")); err == nil {
		t.Error("written outside the share")
	}
}

func TestTrimAndPurge(t *testing.T) {
	s, _ := setup(t)
	s.Cap = 8
	first := keep(t, s, "/1", "aaaaa")
	keep(t, s, "/2", "bbbbb")
	items, _ := s.List(ctx)
	if len(items) != 1 || items[0].Path != "/2" {
		t.Fatalf("over the cap: %+v", items)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, first.File)); err == nil {
		t.Error("trimmed file still on disk")
	}
	if err := s.Purge(ctx, time.Now().Add(31*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if items, _ := s.List(ctx); len(items) != 0 {
		t.Errorf("after 31 days: %+v", items)
	}
	if events, _ := s.Events(ctx); len(events) == 0 {
		t.Error("events went too early")
	}
	s.Purge(ctx, time.Now().Add(366*24*time.Hour))
	if events, _ := s.Events(ctx); len(events) != 0 {
		t.Errorf("after a year: %+v", events)
	}
}
