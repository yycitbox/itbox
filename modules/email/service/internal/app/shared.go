package app

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// A shared mailbox, such as sales@, belongs to nobody: the administrator adds
// it and picks who reads and answers it.

type sharedBody struct {
	Address  string   `json:"address"`
	Name     string   `json:"name"`
	Password string   `json:"password"`
	Members  []string `json:"members"`
}

// members checks each against the company directory.
func (a *App) members(ctx context.Context, names []string) ([]string, error) {
	out := []string{}
	for _, name := range names {
		person, err := a.person(ctx, name)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(out, person) {
			out = append(out, person)
		}
	}
	if len(out) == 0 {
		return nil, bad("Choose who uses this mailbox.")
	}
	return out, nil
}

func (a *App) setMembers(ctx context.Context, id int64, members []string) error {
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM mail_members WHERE account_id = $1`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO mail_members (account_id, username) SELECT $1, unnest($2::text[])`, id, members); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *App) addShared(r *http.Request) (any, error) {
	var in sharedBody
	if err := read(r, &in); err != nil {
		return nil, err
	}
	addr, err := address(in.Address)
	if err != nil {
		return nil, err
	}
	if in.Password == "" || len(in.Name) > 200 {
		return nil, bad("Enter the mailbox password.")
	}
	members, err := a.members(r.Context(), in.Members)
	if err != nil {
		return nil, err
	}
	if err := a.check(r.Context(), addr, in.Password); err != nil {
		return nil, err
	}
	id, err := a.addAccount(r.Context(), "", addr, in.Name, in.Password)
	if err != nil {
		return nil, err
	}
	return map[string]int64{"id": id}, a.setMembers(r.Context(), id, members)
}

func (a *App) changeShared(r *http.Request) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	rows, err := a.accounts(r.Context(), `WHERE id = $1 AND username = ''`, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errNotFound
	}
	var in sharedBody
	if err := read(r, &in); err != nil {
		return nil, err
	}
	if len(in.Name) > 200 {
		return nil, bad("That name is too long.")
	}
	members, err := a.members(r.Context(), in.Members)
	if err != nil {
		return nil, err
	}
	if in.Password != "" {
		if err := a.check(r.Context(), rows[0].Address, in.Password); err != nil {
			return nil, err
		}
		if _, err := a.addAccount(r.Context(), "", rows[0].Address, in.Name, in.Password); err != nil {
			return nil, err
		}
	} else if _, err := a.DB.Exec(r.Context(), `UPDATE mail_accounts SET name = $2 WHERE id = $1`, id, strings.TrimSpace(in.Name)); err != nil {
		return nil, err
	}
	return nil, a.setMembers(r.Context(), id, members)
}

// withMembers fills in who uses each shared mailbox, for the admin's page.
func (a *App) withMembers(ctx context.Context, accounts []account) error {
	rows, err := a.DB.Query(ctx, `SELECT account_id, username FROM mail_members ORDER BY username`)
	if err != nil {
		return err
	}
	members := map[int64][]string{}
	var id int64
	var name string
	if _, err := pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		members[id] = append(members[id], name)
		return nil
	}); err != nil {
		return err
	}
	for i := range accounts {
		accounts[i].Members = members[accounts[i].ID]
	}
	return nil
}
