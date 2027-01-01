package store

import (
	"database/sql"
	"time"

	"github.com/403-html/sheaf/internal/classify"
)

// Targets of a move, as saved in batches.trash.
const (
	ToArchive = iota
	ToTrash
	ToSpam
	ToFolder
)

// Move states: pending (sent, result unknown), done, undone.
type Move struct {
	ID        int64
	MessageID string
	Src       string // empty means the inbox
	SrcUID    uint32
	Folder    string
	DestValid uint32
	DestUID   uint32
	State     string
}

type Batch struct {
	ID        int64  `json:"id"`
	Account   int64  `json:"account"`
	Title     string `json:"title"`
	Automatic bool   `json:"automatic"`
	To        int    `json:"to"`
	At        int64  `json:"at"`
	Moved     int    `json:"moved"`
	Undone    int    `json:"undone"`
	Folder    string `json:"folder"` // where the mails went
}

// ---- undo log ----

func (s *Store) NewBatch(acct int64, title, rule string, automatic bool, to int) (int64, error) {
	answer, err := s.db.Exec(`INSERT INTO batches(account_id,title,rule,automatic,trash,at) VALUES(?,?,?,?,?,?)`, acct, title, rule, automatic, to, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	return answer.LastInsertId()
}

// LogPending writes the intent before the server gets the move command.
func (s *Store) LogPending(batch, acct int64, folder string, msgs []*classify.Msg) error {
	return s.tx(func(tx *sql.Tx) error {
		for _, msg := range msgs {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO moves(batch_id,account_id,message_id,src,src_uidvalidity,src_uid,folder,state) VALUES(?,?,?,?,?,?,?,'pending')`,
				batch, acct, msg.MessageID, msg.Folder, msg.UIDValidity, msg.UID, folder); err != nil {
				return err
			}
		}
		return nil
	})
}

// Unsettled lists the folders with moves of unknown result.
func (s *Store) Unsettled(acct int64) ([]string, error) {
	return query(s, func(cursor *sql.Rows, value *string) error { return cursor.Scan(value) }, `SELECT DISTINCT src FROM moves WHERE account_id=? AND state='pending' ORDER BY src`, acct)
}

// DropEmpty removes undo entries that moved nothing.
func (s *Store) DropEmpty(acct int64) error {
	_, err := s.db.Exec(`DELETE FROM batches WHERE account_id=? AND id NOT IN (SELECT batch_id FROM moves)`, acct)
	return err
}

// Left is what the server says after a move: the mails that are still in the folder, and where the others are.
type Left struct {
	Folder       string
	Validity     uint32
	All          map[uint32]bool
	DestValidity uint32
	Dest         map[uint32]uint32 // the old UID to the new one
}

// Settle resolves pending moves of one folder. Mails still in it did not move.
func (s *Store) Settle(acct int64, left Left) error {
	return s.tx(func(tx *sql.Tx) error {
		moves, err := pendingMoves(tx, acct, left.Folder)
		if err != nil {
			return err
		}
		for _, move := range moves {
			if move.validity == left.Validity && left.All[move.uid] {
				_, err = tx.Exec(`DELETE FROM moves WHERE id=?`, move.id)
			} else {
				err = finish(tx, acct, left, move)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}

type pendingMove struct {
	id            int64
	validity, uid uint32
}

func pendingMoves(tx *sql.Tx, acct int64, folder string) (moves []pendingMove, err error) {
	rows, err := tx.Query(`SELECT id, src_uidvalidity, src_uid FROM moves WHERE account_id=? AND src=? AND state='pending'`, acct, folder)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var move pendingMove
		if err := rows.Scan(&move.id, &move.validity, &move.uid); err != nil {
			return nil, err
		}
		moves = append(moves, move)
	}
	return moves, rows.Err()
}

// finish writes down that the mail moved, and takes it out of the lists.
func finish(tx *sql.Tx, acct int64, left Left, move pendingMove) error {
	if _, err := tx.Exec(`UPDATE moves SET state='done', dest_uidvalidity=?, dest_uid=? WHERE id=?`, left.DestValidity, left.Dest[move.uid], move.id); err != nil {
		return err
	}
	for _, table := range []Table{Inbox, Spam} {
		if _, err := tx.Exec(`DELETE FROM `+string(table)+` WHERE account_id=? AND folder=? AND uidvalidity=? AND uid=?`, acct, left.Folder, move.validity, move.uid); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Batches() ([]Batch, error) {
	return query(s, func(cursor *sql.Rows, batch *Batch) error {
		return cursor.Scan(&batch.ID, &batch.Account, &batch.Title, &batch.Automatic, &batch.To, &batch.At, &batch.Moved, &batch.Undone, &batch.Folder)
	}, `SELECT b.id,b.account_id,b.title,b.automatic,b.trash,b.at,COUNT(m.id),COALESCE(SUM(m.state='undone'),0),MAX(m.folder)
	 FROM batches b JOIN moves m ON m.batch_id=b.id GROUP BY b.id ORDER BY b.id DESC LIMIT 500`)
}

// Use tells when a rule moved mail for the last time, and how many mails in all.
type Use struct {
	At    int64 `json:"at"`
	Count int   `json:"count"`
}

// Used has the keys "r1" for Rule 1 and "s1" for Sweep 1.
// It adds what the log had before the user cleaned it.
func (s *Store) Used() (map[string]Use, error) {
	type row struct {
		key string
		Use
	}
	out, err := s.logged()
	if err != nil {
		return nil, err
	}
	old, err := query(s, func(cursor *sql.Rows, record *row) error { return cursor.Scan(&record.key, &record.At, &record.Count) }, `SELECT key,at,count FROM uses`)
	for _, record := range old {
		out[record.key] = Use{max(out[record.key].At, record.At), out[record.key].Count + record.Count}
	}
	return out, err
}

// logged counts only what is in the log now.
// Old batches have no rule, or a replaced one, so title, target and time must match.
func (s *Store) logged() (map[string]Use, error) {
	type row struct {
		key string
		Use
	}
	rows, err := query(s, func(cursor *sql.Rows, record *row) error { return cursor.Scan(&record.key, &record.At, &record.Count) }, `
WITH b AS MATERIALIZED (SELECT b.id,b.account_id,b.title,b.rule,b.automatic,b.trash,b.at,COUNT(*) n
  FROM batches b JOIN moves m ON m.batch_id=b.id AND m.state IN ('done','undone') GROUP BY b.id),
 rk AS MATERIALIZED (SELECT 'r'||id k, sender||': '||pattern title, * FROM rules),
 wk AS MATERIALIZED (SELECT 's'||id k, (CASE field WHEN 'any' THEN 'Any sender' ELSE value END)||': '||pattern title, * FROM sweeps),
 ro AS MATERIALIZED (SELECT * FROM b WHERE rule NOT IN (SELECT k FROM rk)),
 wo AS MATERIALIZED (SELECT * FROM b WHERE rule NOT IN (SELECT k FROM wk))
SELECT k, MAX(at), SUM(n) FROM (
 SELECT rk.k, b.at, b.n FROM rk JOIN b ON b.rule=rk.k
 UNION ALL SELECT r.k, b.at, b.n FROM rk r JOIN ro b ON b.title=r.title AND r.account_id IN (0,b.account_id) AND r.action NOT LIKE 'group:%' AND r.action<>'keep'
  AND b.trash=(CASE r.action WHEN 'spam' THEN 2 ELSE 0 END) AND (b.automatic OR b.at>=r.at)
 UNION ALL SELECT wk.k, b.at, b.n FROM wk JOIN b ON b.rule=wk.k
 UNION ALL SELECT w.k, b.at, b.n FROM wk w JOIN wo b ON b.title=w.title AND w.account_id IN (0,b.account_id) AND b.trash=1 AND (b.automatic OR b.at>=w.at)
) GROUP BY k`)
	out := map[string]Use{}
	for _, record := range rows {
		out[record.key] = record.Use
	}
	return out, err
}

func (s *Store) BatchMoves(batch int64) (acct int64, moves []Move, err error) {
	if err = s.db.QueryRow(`SELECT account_id FROM batches WHERE id=?`, batch).Scan(&acct); err != nil {
		return
	}
	moves, err = query(s, func(cursor *sql.Rows, move *Move) error {
		return cursor.Scan(&move.ID, &move.MessageID, &move.Src, &move.SrcUID, &move.Folder, &move.DestValid, &move.DestUID, &move.State)
	}, `SELECT id,message_id,src,src_uid,folder,dest_uidvalidity,dest_uid,state FROM moves WHERE batch_id=? AND state='done'`, batch)
	return
}

func (s *Store) MarkUndone(ids []int64) error {
	return s.tx(func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.Exec(`UPDATE moves SET state='undone' WHERE id=?`, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// SentToSpam lists the mails that Sheaf moved to spam, and that were not put back.
func (s *Store) SentToSpam() (map[string]bool, error) {
	ids, err := query(s, func(cursor *sql.Rows, value *string) error {
		var acct int64
		var id string
		err := cursor.Scan(&acct, &id)
		*value = MailKey(acct, id)
		return err
	}, `SELECT m.account_id,m.message_id FROM moves m JOIN batches b ON b.id=m.batch_id WHERE b.trash=? AND m.state='done' AND m.message_id<>''`, ToSpam)
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}

// Undone lists the mails that rules must not move again.
func (s *Store) Undone(acct int64) (map[string]bool, error) {
	ids, err := query(s, func(cursor *sql.Rows, value *string) error { return cursor.Scan(value) }, `SELECT message_id FROM moves WHERE account_id=? AND state='undone' UNION SELECT message_id FROM stays WHERE account_id=?`, acct, acct)
	set := map[string]bool{}
	for _, id := range ids {
		set[id] = true
	}
	return set, err
}

// MovedTo lists the mails that the app moved to this folder before.
func (s *Store) MovedTo(acct int64, folder string) (map[string]bool, error) {
	ids, err := query(s, func(cursor *sql.Rows, value *string) error { return cursor.Scan(value) }, `SELECT DISTINCT message_id FROM moves WHERE account_id=? AND folder=? AND state='done'`, acct, folder)
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}
