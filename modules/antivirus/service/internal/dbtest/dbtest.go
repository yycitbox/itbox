// Package dbtest gives each test its own PostgreSQL schema.
package dbtest

import (
	"context"
	"crypto/rand"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"it-platform/antivirus/internal/dbx"
)

func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := t.Context()
	owner, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "t_" + strings.ToLower(rand.Text())
	if _, err := owner.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		owner.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		owner.Close(context.Background())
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
	if _, err := db.Exec(ctx, `
		CREATE TABLE system_log (level text, source text, message text);
		CREATE TABLE platform_settings (id boolean primary key, alert_webhook text not null default '');
		INSERT INTO platform_settings (id) VALUES (true);
		CREATE TABLE sessions (token text, email text);
		CREATE FUNCTION itp_admin_email(t text) RETURNS SETOF text LANGUAGE sql
			AS 'SELECT email FROM sessions WHERE token = t';`); err != nil {
		t.Fatal(err)
	}
	if err := dbx.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	return db
}
