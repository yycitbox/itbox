package api

import "context"

// forgetMail removes a deleted user's mail accounts from the Email module, so
// a new person given the same username does not inherit them. The module then
// drops its copies of their mail; nothing at the provider is touched. Does
// nothing when the module was never installed.
func (s *Server) forgetMail(ctx context.Context, username string) error {
	// Their own mailboxes, and their place in shared ones and what they sign
	// there with. Older versions of the module have only the first.
	for _, table := range []string{"mail_accounts", "mail_members", "mail_signatures"} {
		var installed bool
		if err := s.DB.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, table).Scan(&installed); err != nil {
			return err
		}
		if !installed {
			continue
		}
		if _, err := s.DB.Exec(ctx, `DELETE FROM `+table+` WHERE username = $1`, username); err != nil {
			return err
		}
	}
	return nil
}
