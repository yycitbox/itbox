package app

import (
	"net/http"
	"slices"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/jackc/pgx/v5"
)

const maxAtOnce = 200

// bulk does one thing to several messages: delete, move, read or unread. All
// of them are looked up first, so a wrong one stops the request before
// anything has changed.
func (a *App) bulk(r *http.Request, user string) (any, error) {
	var in struct {
		Do     string  `json:"do"`
		IDs    []int64 `json:"ids"`
		Folder int64   `json:"folder"`
	}
	if err := read(r, &in); err != nil {
		return nil, err
	}
	if !slices.Contains([]string{"delete", "move", "read", "unread"}, in.Do) {
		return nil, bad("That request could not be read.")
	}
	if len(in.IDs) == 0 || len(in.IDs) > maxAtOnce {
		return nil, bad("Choose up to 200 messages.")
	}
	var folders []int64 // in the order first met
	groups := map[int64][]stored{}
	for _, id := range in.IDs {
		m, err := a.owns(r.Context(), user, id)
		if err != nil {
			return nil, err
		}
		if groups[m.FolderID] == nil {
			folders = append(folders, m.FolderID)
		}
		groups[m.FolderID] = append(groups[m.FolderID], m)
	}
	var to string
	if in.Do == "move" {
		var account int64
		if err := a.DB.QueryRow(r.Context(), `SELECT account_id, name FROM mail_folders WHERE id = $1`, in.Folder).Scan(&account, &to); err != nil {
			return nil, found(err)
		}
		for _, group := range groups {
			if group[0].AccountID != account {
				return nil, errNotFound
			}
		}
		delete(groups, in.Folder) // already there
	}
	for _, folder := range folders {
		group := groups[folder]
		if group == nil {
			continue
		}
		var err error
		switch in.Do {
		case "read", "unread":
			err = a.seen(r, group, in.Do == "read")
		case "move":
			err = a.take(r.Context(), group, func(c *imapclient.Client, set imap.UIDSet) error {
				_, err := c.Move(set, to).Wait()
				return err
			})
		case "delete":
			err = a.bin(r.Context(), group)
		}
		if err != nil {
			return nil, err
		}
	}
	return nil, nil
}

func uids(group []stored) imap.UIDSet {
	var set imap.UIDSet
	for _, m := range group {
		set.AddNum(m.uid)
	}
	return set
}

func (a *App) seen(r *http.Request, group []stored, on bool) error {
	err := a.onServer(r.Context(), group[0], true, func(c *imapclient.Client) error {
		return store(c, uids(group), on, imap.FlagSeen)
	})
	if err != nil {
		return err
	}
	ids := make([]int64, len(group))
	for i, m := range group {
		ids[i] = m.ID
	}
	_, err = a.DB.Exec(r.Context(), `UPDATE mail_messages SET seen = $2 WHERE id = ANY($1)`, ids, on)
	return err
}

// emptyFolder deletes everything in Trash or Junk for good, including what has
// not been copied here yet.
func (a *App) emptyFolder(r *http.Request, user string) (any, error) {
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
	var name, role string
	if err := a.DB.QueryRow(r.Context(), `SELECT name, role FROM mail_folders WHERE id = $1 AND account_id = $2`, folder, account).Scan(&name, &role); err != nil {
		return nil, found(err)
	}
	if role != "trash" && role != "junk" {
		return nil, bad("Only Trash and Junk can be emptied.")
	}
	_, c, err := a.open(r.Context(), account, nil)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	sel, err := c.Select(name, nil).Wait()
	if err != nil {
		return nil, err
	}
	if sel.NumMessages > 0 {
		everything := imap.UIDSet{imap.UIDRange{Start: 1, Stop: 0}}
		if err := store(c, everything, true, imap.FlagDeleted); err != nil {
			return nil, err
		}
		if err := c.Expunge().Close(); err != nil {
			return nil, err
		}
	}
	if err := c.Logout().Wait(); err != nil {
		return nil, err
	}
	rows, err := a.DB.Query(r.Context(), `DELETE FROM mail_messages WHERE folder_id = $1 RETURNING id`, folder)
	if err != nil {
		return nil, err
	}
	gone, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, err
	}
	a.removeFiles(account, gone)
	a.kick(account)
	return nil, nil
}
