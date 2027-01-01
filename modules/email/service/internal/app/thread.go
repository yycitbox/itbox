package app

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
)

// thread lists the other messages of the same conversation, oldest first: those
// this one answers, those answering it, and those answering the same first one.
// It goes by the mail headers, not the subject.
func (a *App) thread(ctx context.Context, m stored) ([]summary, error) {
	ids := strings.Fields(m.refs)
	if m.messageID != "" {
		ids = append(ids, m.messageID)
	}
	if len(ids) == 0 {
		return []summary{}, nil
	}
	// A message kept in two folders is listed once, from the more usual one.
	rows, err := a.DB.Query(ctx, `SELECT * FROM (
		SELECT DISTINCT ON (coalesce(nullif(m.message_id, ''), m.id::text)) `+summaryColumns+mine+`
		WHERE f.account_id = $1 AND m.message_id <> $2 AND m.id <> $3
			AND f.role NOT IN ('trash', 'junk', 'drafts')
			AND (m.message_id = ANY($4) OR string_to_array(m.refs, ' ') && $4)
		ORDER BY coalesce(nullif(m.message_id, ''), m.id::text), array_position(ARRAY['inbox','sent'], f.role), m.id
	) t ORDER BY sent_at, id LIMIT 50`, m.AccountID, m.messageID, m.ID, ids)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[summary])
	if out == nil {
		out = []summary{}
	}
	return out, err
}
