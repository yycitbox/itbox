package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// folderName reads and checks the name typed for a folder. A slash would nest
// it in another on most servers, and * and % are wildcards there.
func folderName(r *http.Request) (string, error) {
	var in struct {
		Name string `json:"name"`
	}
	if err := read(r, &in); err != nil {
		return "", err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || utf8.RuneCountInString(name) > 60 || strings.ContainsAny(name, `/\*%`) ||
		strings.ContainsFunc(name, unicode.IsControl) || strings.EqualFold(name, "inbox") {
		return "", bad(`Give the folder a short name without / \ * or %.`)
	}
	return name, nil
}

// onAccount runs fn on a fresh connection to the account.
func (a *App) onAccount(ctx context.Context, account int64, fn func(*imapclient.Client) error) error {
	_, c, err := a.open(ctx, account, nil)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := fn(c); err != nil {
		var answer *imap.Error
		if errors.As(err, &answer) && answer.Code == imap.ResponseCodeAlreadyExists {
			return refuse(http.StatusConflict, "There is already a folder with that name.")
		}
		return err
	}
	return c.Logout().Wait()
}

func (a *App) createFolder(r *http.Request, user string) (any, error) {
	account, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	if _, err := a.owned(r.Context(), user, account); err != nil {
		return nil, err
	}
	name, err := folderName(r)
	if err != nil {
		return nil, err
	}
	if err := a.onAccount(r.Context(), account, func(c *imapclient.Client) error { return c.Create(name, nil).Wait() }); err != nil {
		return nil, err
	}
	var id int64
	err = a.DB.QueryRow(r.Context(), `INSERT INTO mail_folders (account_id, name) VALUES ($1, $2)
		ON CONFLICT (account_id, name) DO UPDATE SET name = excluded.name RETURNING id`, account, name).Scan(&id)
	a.kick(account)
	return map[string]int64{"id": id}, err
}

// renameFolder renames a folder a person made; Inbox, Sent, Trash and the like
// keep their names.
func (a *App) renameFolder(r *http.Request, user string) (any, error) {
	account, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	folder, err := pathID(r, "folder")
	if err != nil {
		return nil, err
	}
	if _, err := a.owned(r.Context(), user, account); err != nil {
		return nil, err
	}
	name, err := folderName(r)
	if err != nil {
		return nil, err
	}
	var old, role string
	if err := a.DB.QueryRow(r.Context(), `SELECT name, role FROM mail_folders WHERE id = $1 AND account_id = $2`, folder, account).Scan(&old, &role); err != nil {
		return nil, found(err)
	}
	if role != "" {
		return nil, bad("This folder keeps its name.")
	}
	to := name
	if err := a.onAccount(r.Context(), account, func(c *imapclient.Client) error {
		// One inside another folder stays there.
		listed, err := c.List("", old, nil).Collect()
		if err != nil {
			return err
		}
		if len(listed) == 1 && listed[0].Delim != 0 {
			if i := strings.LastIndex(old, string(listed[0].Delim)); i >= 0 {
				to = old[:i+1] + name
			}
		}
		if to == old {
			return nil
		}
		return c.Rename(old, to, nil).Wait()
	}); err != nil {
		return nil, err
	}
	_, err = a.DB.Exec(r.Context(), `UPDATE mail_folders SET name = $2 WHERE id = $1`, folder, to)
	a.kick(account)
	return nil, err
}
