package api

import (
	"context"
	"testing"

	"it-platform/backend/internal/testdb"
)

func TestDeletingUserForgetsTheirChats(t *testing.T) {
	ctx := context.Background()
	s := &Server{DB: testdb.New(t)}
	if err := s.forgetChats(ctx, "ann"); err != nil {
		t.Fatalf("without the module: %v", err)
	}
	if _, err := s.DB.Exec(ctx, `CREATE TABLE ai_chats (owner text);
		INSERT INTO ai_chats VALUES ('staff:ann'), ('staff:ben'), ('admin:ann')`); err != nil {
		t.Fatal(err)
	}
	if err := s.forgetChats(ctx, "Ann"); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := s.DB.QueryRow(ctx, `SELECT string_agg(owner, ',' ORDER BY owner) FROM ai_chats`).Scan(&got); err != nil || got != "admin:ann,staff:ben" {
		t.Fatal(got, err)
	}
}
