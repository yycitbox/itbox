// Package auth checks the admin session the platform issued, by reading it
// through the platform's own database function.
package auth

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrInvalidSession = errors.New("session not found or expired")

// ValidateAdminSession returns the admin's email for an itp_session token.
func ValidateAdminSession(ctx context.Context, db *pgxpool.Pool, token string) (email string, err error) {
	if token == "" {
		return "", ErrInvalidSession
	}
	err = db.QueryRow(ctx, `SELECT * FROM itp_admin_email($1)`, token).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrInvalidSession
	}
	return email, err
}
