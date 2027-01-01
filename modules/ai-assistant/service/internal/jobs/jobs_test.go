package jobs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"it-platform/ai/internal/chats"
	"it-platform/ai/internal/dbx"
)

func stores(t *testing.T) (Store, chats.Store) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := t.Context()
	schema := fmt.Sprintf("j%d", time.Now().UnixNano())
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close(context.Background())
	})
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := dbx.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	return Store{DB: db}, chats.Store{DB: db}
}

func add(t *testing.T, s Store, c chats.Store, owner string, due time.Duration, daily bool) Job {
	t.Helper()
	chat, _, _, err := c.Start(t.Context(), owner, 0, "", "do it")
	if err != nil {
		t.Fatal(err)
	}
	j, err := s.Add(t.Context(), Job{Owner: owner, Chat: chat.ID, Task: "do it", NextRun: time.Now().Add(due), Zone: "UTC", Daily: daily, Grant: 7, Secret: "s"})
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func one(t *testing.T, s Store, owner string) Job {
	t.Helper()
	all, err := s.List(t.Context(), owner)
	if err != nil || len(all) != 1 {
		t.Fatal(all, err)
	}
	return all[0]
}

func TestTenthJobIsTheLast(t *testing.T) {
	s, c := stores(t)
	for range 10 {
		add(t, s, c, "staff:ann", time.Hour, false)
	}
	chat, _, _, err := c.Start(t.Context(), "staff:ann", 0, "", "one more")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Add(t.Context(), Job{Owner: "staff:ann", Chat: chat.ID, Task: "x", NextRun: time.Now(), Zone: "UTC", Secret: "s"})
	if !errors.Is(err, ErrTooMany) {
		t.Fatal(err)
	}
	add(t, s, c, "staff:ben", time.Hour, false)
}

func TestTakeDueTakesTheOldestOnce(t *testing.T) {
	s, c := stores(t)
	add(t, s, c, "staff:ann", time.Hour, false)
	late := add(t, s, c, "staff:ann", -time.Hour, false)
	later := add(t, s, c, "staff:ann", -time.Minute, false)
	for _, want := range []Job{late, later} {
		got, ok, err := s.TakeDue(t.Context(), time.Now(), nil)
		if err != nil || !ok || got.ID != want.ID || got.State != Working || got.Secret != "s" || got.Grant != 7 {
			t.Fatal(got, ok, err)
		}
	}
	if _, ok, err := s.TakeDue(t.Context(), time.Now(), nil); ok || err != nil {
		t.Fatal(ok, err)
	}
}

func TestFinishAndDaily(t *testing.T) {
	s, c := stores(t)
	add(t, s, c, "staff:ann", -time.Minute, true)
	j, _, _ := s.TakeDue(t.Context(), time.Now(), nil)
	next := time.Now().Add(24 * time.Hour)
	if err := s.Passed(t.Context(), j.ID, &next); err != nil {
		t.Fatal(err)
	}
	if err := s.Finish(t.Context(), j.ID, "model", true); err != nil {
		t.Fatal(err)
	}
	if got := one(t, s, "staff:ann"); got.State != Waiting || got.Error != "model" || got.LastRun == nil || got.NextRun.Before(time.Now().Add(23*time.Hour)) {
		t.Fatal(got)
	}
	// Refused for good: a daily job ends too.
	s.DB.Exec(t.Context(), `UPDATE ai_jobs SET next_run = now()`)
	j, _, _ = s.TakeDue(t.Context(), time.Now(), nil)
	s.Finish(t.Context(), j.ID, "no_access", false)
	if got := one(t, s, "staff:ann"); got.State != Failed {
		t.Fatal(got)
	}
}

func TestAnotherOwnerCannotStopOrDelete(t *testing.T) {
	s, c := stores(t)
	j := add(t, s, c, "staff:ann", time.Hour, false)
	if _, err := s.Stop(t.Context(), "staff:ben", j.ID); !errors.Is(err, chats.ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := s.Delete(t.Context(), "staff:ben", j.ID); !errors.Is(err, chats.ErrNotFound) {
		t.Fatal(err)
	}
	got, err := s.Stop(t.Context(), "staff:ann", j.ID)
	if err != nil || got.Grant != 7 || got.Secret != "s" || one(t, s, "staff:ann").State != Stopped {
		t.Fatal(got, err)
	}
	if err := s.Finish(t.Context(), j.ID, "", false); err != nil || one(t, s, "staff:ann").State != Stopped {
		t.Fatal("a stopped job was finished over", err)
	}
	if _, err := s.Delete(t.Context(), "staff:ann", j.ID); err != nil {
		t.Fatal(err)
	}
}

func TestDeletingTheChatDeletesItsJobs(t *testing.T) {
	s, c := stores(t)
	j := add(t, s, c, "staff:ann", time.Hour, false)
	of, err := s.OfChat(t.Context(), "staff:ann", j.Chat)
	if err != nil || len(of) != 1 || of[0].Grant != 7 {
		t.Fatal(of, err)
	}
	if err := c.Delete(t.Context(), "staff:ann", j.Chat); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.List(t.Context(), "staff:ann"); len(all) != 0 {
		t.Fatal(all)
	}
}

func TestRecoverAfterARestart(t *testing.T) {
	s, c := stores(t)
	add(t, s, c, "staff:before", -time.Minute, false)
	used := add(t, s, c, "staff:used", -time.Minute, false)
	daily := add(t, s, c, "staff:daily", -time.Minute, true)
	for range 3 {
		s.TakeDue(t.Context(), time.Now(), nil)
	}
	s.Passed(t.Context(), used.ID, nil)
	s.Passed(t.Context(), daily.ID, new(time.Now().Add(time.Hour)))
	if err := s.Recover(t.Context()); err != nil {
		t.Fatal(err)
	}
	for owner, want := range map[string]string{"staff:before": Waiting, "staff:used": Failed, "staff:daily": Waiting} {
		got := one(t, s, owner)
		if got.State != want || (want == Failed && got.Error != "interrupted") {
			t.Error(owner, got)
		}
	}
}

func TestOpeningAChatClearsUnseen(t *testing.T) {
	_, c := stores(t)
	chat, _, _, _ := c.Start(t.Context(), "staff:ann", 0, "", "hi")
	if err := c.Mark(t.Context(), chat.ID); err != nil {
		t.Fatal(err)
	}
	if all, _, _ := c.List(t.Context(), "staff:ann", 0); !all[0].Unseen {
		t.Fatal("not marked")
	}
	if _, _, err := c.Get(t.Context(), "staff:ben", chat.ID); err == nil {
		t.Fatal("another owner opened it")
	}
	if all, _, _ := c.List(t.Context(), "staff:ann", 0); !all[0].Unseen {
		t.Fatal("cleared by someone else")
	}
	c.Get(t.Context(), "staff:ann", chat.ID)
	if all, _, _ := c.List(t.Context(), "staff:ann", 0); all[0].Unseen {
		t.Fatal("still marked")
	}
}
