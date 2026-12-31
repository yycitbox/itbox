package chats

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"it-platform/ai/internal/dbx"
	"it-platform/ai/internal/platform"
	"it-platform/ai/internal/think"
)

func store(t *testing.T) Store {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := t.Context()
	schema := fmt.Sprintf("c%d", time.Now().UnixNano())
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
	return Store{DB: db}
}

func start(t *testing.T, s Store, owner string, chat int64, question string) (Chat, int64, []Message) {
	t.Helper()
	c, m, before, err := s.Start(t.Context(), owner, chat, "", question)
	if err != nil {
		t.Fatal(err)
	}
	return c, m, before
}

func TestStartAndReadBack(t *testing.T) {
	s := store(t)
	long := strings.Repeat("é", 100)
	c, m, before := start(t, s, "staff:ann", 0, long)
	if len([]rune(c.Title)) != 60 || len(before) != 0 {
		t.Fatalf("title %q, before %v", c.Title, before)
	}
	d := Detail{Steps: []string{"wiki"}, Sources: []byte(`[{"path":"a","title":"A"}]`), General: true}
	if err := s.Finish(t.Context(), m, "Two weeks.", d, Done); err != nil {
		t.Fatal(err)
	}
	for range 7 {
		start(t, s, "staff:ann", c.ID, "again")
	}
	_, _, before = start(t, s, "staff:ann", c.ID, "last")
	if len(before) != 6 || before[0].Question != "again" {
		t.Fatalf("before: %v", before)
	}
	got, messages, err := s.Get(t.Context(), "staff:ann", c.ID)
	if err != nil || got.Title != c.Title || len(messages) != 9 {
		t.Fatal(got, len(messages), err)
	}
	first := messages[0]
	if first.Question != long || first.Answer != "Two weeks." || first.State != Done || !first.Detail.General || first.Detail.Steps[0] != "wiki" || len(first.Detail.Sources) == 0 {
		t.Fatalf("%+v", first)
	}
}

func TestOnlyTheOwner(t *testing.T) {
	s := store(t)
	c, _, _ := start(t, s, "staff:ann", 0, "mine")
	ctx := t.Context()
	for _, other := range []string{"staff:ben", "admin:boss@example.test"} {
		_, _, _, errStart := s.Start(ctx, other, c.ID, "", "q")
		_, _, errGet := s.Get(ctx, other, c.ID)
		for _, err := range []error{errStart, errGet, s.Rename(ctx, other, c.ID, "x"), s.Delete(ctx, other, c.ID)} {
			if !errors.Is(err, ErrNotFound) {
				t.Errorf("%s: %v", other, err)
			}
		}
		if list, _, err := s.List(ctx, other, 0); err != nil || len(list) != 0 {
			t.Errorf("%s sees %v %v", other, list, err)
		}
	}
	if _, messages, err := s.Get(ctx, "staff:ann", c.ID); err != nil || len(messages) != 1 {
		t.Fatal(messages, err)
	}
}

func TestFinishAfterDelete(t *testing.T) {
	s := store(t)
	c, m, _ := start(t, s, "staff:ann", 0, "q")
	if err := s.Delete(t.Context(), "staff:ann", c.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Finish(t.Context(), m, "late", Detail{}, Done); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := s.DB.QueryRow(t.Context(), `SELECT count(*) FROM ai_messages`).Scan(&left); err != nil || left != 0 {
		t.Fatal(left, err)
	}
}

func TestSavedFactsAreCut(t *testing.T) {
	s := store(t)
	c, m, _ := start(t, s, "staff:ann", 0, "q")
	params := map[string]string{"text": strings.Repeat("é", 1000), "path": "a/b"}
	d := Detail{Facts: []think.Fact{{N: 1, Tool: "wiki", Finding: platform.Finding{Code: "wiki_page", Params: params}}}}
	if err := s.Finish(t.Context(), m, "a", d, Done); err != nil {
		t.Fatal(err)
	}
	if len([]rune(params["text"])) != 1000 {
		t.Fatal("the caller's fact was changed")
	}
	_, messages, err := s.Get(t.Context(), "staff:ann", c.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := messages[0].Detail.Facts[0].Params
	if len([]rune(got["text"])) != 300 || got["path"] != "a/b" {
		t.Fatal(got)
	}
}

func TestListPages(t *testing.T) {
	s := store(t)
	ctx := t.Context()
	first, m, _ := start(t, s, "staff:ann", 0, "first")
	for range 50 {
		start(t, s, "staff:ann", 0, "more")
	}
	list, more, err := s.List(ctx, "staff:ann", 0)
	if err != nil || len(list) != 50 || !more {
		t.Fatal(len(list), more, err)
	}
	list, more, err = s.List(ctx, "staff:ann", 50)
	if err != nil || len(list) != 1 || more || list[0].ID != first.ID {
		t.Fatal(list, more, err)
	}
	if err := s.Finish(ctx, m, "a", Detail{}, Done); err != nil {
		t.Fatal(err)
	}
	if list, _, _ = s.List(ctx, "staff:ann", 0); list[0].ID != first.ID {
		t.Fatal("the chat last used is not first")
	}
}

func TestRecover(t *testing.T) {
	s := store(t)
	c, _, _ := start(t, s, "staff:ann", 0, "q")
	if err := s.Recover(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, messages, err := s.Get(t.Context(), "staff:ann", c.ID); err != nil || messages[0].State != Stopped {
		t.Fatal(messages, err)
	}
}
