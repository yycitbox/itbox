package api

import (
	"context"
	"testing"

	"it-platform/backend/internal/testdb"
)

func TestDeletingUserForgetsTheirMail(t *testing.T) {
	ctx := context.Background()
	s := &Server{DB: testdb.New(t)}
	if err := s.forgetMail(ctx, "ann"); err != nil {
		t.Fatalf("without the module: %v", err)
	}
	if _, err := s.DB.Exec(ctx, `CREATE TABLE mail_accounts (username text);
		INSERT INTO mail_accounts VALUES ('ann'), ('ben')`); err != nil {
		t.Fatal(err)
	}
	if err := s.forgetMail(ctx, "ann"); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := s.DB.QueryRow(ctx, `SELECT string_agg(username, ',') FROM mail_accounts`).Scan(&got); err != nil || got != "ben" {
		t.Fatal(got, err)
	}
	// Their place in shared mailboxes goes too, where the module has them.
	if _, err := s.DB.Exec(ctx, `CREATE TABLE mail_members (username text);
		INSERT INTO mail_members VALUES ('ben'), ('cy')`); err != nil {
		t.Fatal(err)
	}
	if err := s.forgetMail(ctx, "ben"); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow(ctx, `SELECT string_agg(username, ',') FROM mail_members`).Scan(&got); err != nil || got != "cy" {
		t.Fatal(got, err)
	}
}
