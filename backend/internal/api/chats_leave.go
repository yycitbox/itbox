package api

import (
	"context"
	"strings"
)

// forgetChats removes a member of staff's chats with the AI assistant: a later
// account of the same name must not read them.
func (s *Server) forgetChats(ctx context.Context, username string) error {
	var installed bool
	if err := s.DB.QueryRow(ctx, `SELECT to_regclass('ai_chats') IS NOT NULL`).Scan(&installed); err != nil || !installed {
		return err
	}
	_, err := s.DB.Exec(ctx, `DELETE FROM ai_chats WHERE owner = 'staff:' || $1`, strings.ToLower(username))
	return err
}
