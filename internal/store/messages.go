package store

import (
	"database/sql"
	"strconv"

	"github.com/403-html/sheaf/internal/classify"
)

// Table selects the copy of one mail folder.
type Table string

const (
	Inbox Table = "messages"
	Spam  Table = "spam"
)

// SetUnsub stores a link from the text of a spam mail. "-" means none.
func (s *Store) SetUnsub(id int64, link string) error {
	_, err := s.db.Exec(`UPDATE spam SET unsub=? WHERE id=?`, link, id)
	return err
}

// Keep forgets the copied mails of all other folders.
func (s *Store) Keep(table Table, id int64, folders []string) error {
	query, args := `DELETE FROM `+string(table)+` WHERE account_id=?`, []any{id}
	for _, folder := range folders {
		query += ` AND folder<>?`
		args = append(args, folder)
	}
	_, err := s.db.Exec(query, args...)
	return err
}

func (s *Store) Messages(from Table) ([]*classify.Msg, error) {
	return query(s, func(cursor *sql.Rows, target **classify.Msg) error {
		msg := &classify.Msg{}
		*target = msg
		return cursor.Scan(&msg.ID, &msg.Account, &msg.Kind, &msg.UIDValidity, &msg.UID, &msg.MessageID, &msg.FromName, &msg.FromAddr, &msg.ManyFrom, &msg.Subject,
			&msg.Date, &msg.Flagged, &msg.Auto, &msg.ListUnsub, &msg.ListPost, &msg.DMARCFail, &msg.Seen, &msg.SpamFlag, &msg.Folder, &msg.AuthPass, &msg.Unsub, &msg.UnsubPost, &msg.Group)
	}, `SELECT m.id,account_id,a.kind,uidvalidity,uid,message_id,m.from_name,m.from_addr,many_from,subject,date,flagged,auto,list_unsub,list_post,dmarc_fail,seen,spam_flag,folder,auth_pass,unsub,unsub_post,
	 COALESCE((SELECT name FROM members g WHERE g.account_id=m.account_id AND g.message_id=m.message_id AND m.message_id<>''),'')
	 FROM `+string(from)+` m JOIN accounts a ON a.id=m.account_id ORDER BY date DESC, m.id`)
}

// Seen is what the server says about the mails of one folder.
type Seen struct {
	Folder        string
	Validity      uint32
	UIDs          []uint32
	Flagged, Read map[uint32]bool
}

// Sync removes mails that left the folder and returns the UIDs still unknown.
func (s *Store) Sync(table Table, acct int64, now Seen) (missing []uint32, removed int, err error) {
	err = s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM `+string(table)+` WHERE account_id=? AND folder=? AND uidvalidity<>?`, acct, now.Folder, now.Validity); err != nil {
			return err
		}
		have, err := flagsOf(tx, table, acct, now.Folder)
		if err != nil {
			return err
		}
		for _, uid := range now.UIDs {
			flags, ok := have[uid]
			if !ok {
				missing = append(missing, uid)
				continue
			}
			delete(have, uid)
			if flags == [2]bool{now.Flagged[uid], now.Read[uid]} {
				continue
			}
			if _, err := tx.Exec(`UPDATE `+string(table)+` SET flagged=?, seen=? WHERE account_id=? AND folder=? AND uid=?`, now.Flagged[uid], now.Read[uid], acct, now.Folder, uid); err != nil {
				return err
			}
		}
		removed = len(have)
		for uid := range have {
			if _, err := tx.Exec(`DELETE FROM `+string(table)+` WHERE account_id=? AND folder=? AND uid=?`, acct, now.Folder, uid); err != nil {
				return err
			}
		}
		return nil
	})
	return
}

// flagsOf has the star and the read state of each known mail.
func flagsOf(tx *sql.Tx, table Table, acct int64, folder string) (map[uint32][2]bool, error) {
	rows, err := tx.Query(`SELECT uid, flagged, seen FROM `+string(table)+` WHERE account_id=? AND folder=?`, acct, folder)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	have := map[uint32][2]bool{}
	for rows.Next() {
		var uid uint32
		var flags [2]bool
		if err := rows.Scan(&uid, &flags[0], &flags[1]); err != nil {
			return nil, err
		}
		have[uid] = flags
	}
	return have, rows.Err()
}

func (s *Store) AddMessages(to Table, acct int64, msgs []*classify.Msg) error {
	return s.tx(func(tx *sql.Tx) error {
		for _, msg := range msgs {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO `+string(to)+`(account_id,uidvalidity,uid,message_id,from_name,from_addr,many_from,subject,date,flagged,auto,list_unsub,list_post,dmarc_fail,seen,spam_flag,folder,auth_pass,unsub,unsub_post)
			 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, acct, msg.UIDValidity, msg.UID, msg.MessageID, msg.FromName, msg.FromAddr, msg.ManyFrom, msg.Subject, msg.Date,
				msg.Flagged, msg.Auto, msg.ListUnsub, msg.ListPost, msg.DMARCFail, msg.Seen, msg.SpamFlag, msg.Folder, msg.AuthPass, msg.Unsub, msg.UnsubPost); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetFlag stores a star or read state. The column name is never user input.
func (s *Store) SetFlag(ids []int64, seen, isOn bool) error {
	query := `UPDATE messages SET flagged=? WHERE id=?`
	if seen {
		query = `UPDATE messages SET seen=? WHERE id=?`
	}
	return s.tx(func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.Exec(query, isOn, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// Stay remembers mails that the user put in the inbox, so that no rule takes them.
func (s *Store) Stay(acct int64, messageIDs []string) error {
	return s.tx(func(tx *sql.Tx) error {
		for _, id := range messageIDs {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO stays VALUES(?,?)`, acct, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// MailKey names one mail of one account.
func MailKey(acct int64, messageID string) string {
	return strconv.FormatInt(acct, 10) + " " + messageID
}
