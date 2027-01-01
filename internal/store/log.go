package store

import (
	"database/sql"
)

// LogInfo is a part of the undo log.
type LogInfo struct {
	Entries int `json:"entries"`
	Mails   int `json:"mails"`
}

// oldLog selects finished batches. An entry with a move of unknown result must stay.
const oldLog = `(SELECT id FROM batches WHERE (?1=0 OR account_id=?1) AND at<=?2 AND id NOT IN (SELECT batch_id FROM moves WHERE state='pending'))`

// LogSize gives the bytes of the undo log. Each account gets its share by number of mails.
func (s *Store) LogSize() (map[int64]int64, error) {
	var bytes, all int64
	if err := s.db.QueryRow(`SELECT COALESCE(SUM(pgsize),0) FROM dbstat WHERE aggregate=1 AND name IN
		('batches','moves','moves_batch','moves_state','sqlite_autoindex_moves_1','sqlite_autoindex_moves3_1')`).Scan(&bytes); err != nil {
		return nil, err
	}
	type row struct{ acct, n int64 }
	rows, err := query(s, func(cursor *sql.Rows, record *row) error { return cursor.Scan(&record.acct, &record.n) }, `SELECT account_id,COUNT(*) FROM moves GROUP BY account_id`)
	for _, record := range rows {
		all += record.n
	}
	out := map[int64]int64{}
	for _, record := range rows {
		out[record.acct] = bytes * record.n / all
	}
	return out, err
}

// CountLog counts the entries up to a time. Account 0 means all.
func (s *Store) CountLog(acct, until int64) (i LogInfo, err error) {
	err = s.db.QueryRow(`SELECT COUNT(DISTINCT batch_id),COUNT(*) FROM moves WHERE batch_id IN `+oldLog, acct, until).Scan(&i.Entries, &i.Mails)
	return
}

// CleanLog removes these entries. Rules keep their numbers, and still leave alone
// the mails that the user put back.
func (s *Store) CleanLog(acct, until int64) (LogInfo, error) {
	i, err := s.CountLog(acct, until)
	if err != nil || i.Entries == 0 {
		return i, err
	}
	before, err := s.logged()
	if err != nil {
		return i, err
	}
	err = s.tx(func(tx *sql.Tx) error {
		for _, query := range []string{
			`INSERT OR IGNORE INTO stays SELECT account_id,message_id FROM moves WHERE state='undone' AND message_id<>'' AND batch_id IN ` + oldLog,
			`DELETE FROM moves WHERE batch_id IN ` + oldLog,
			`DELETE FROM batches WHERE id IN ` + oldLog,
		} {
			if _, err := tx.Exec(query, acct, until); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return i, err
	}
	after, err := s.logged()
	if err != nil {
		return i, err
	}
	err = s.tx(func(tx *sql.Tx) error {
		for key, size := range before {
			if number := size.Count - after[key].Count; number > 0 {
				if _, err := tx.Exec(`INSERT INTO uses VALUES(?,?,?) ON CONFLICT(key) DO UPDATE SET at=MAX(at,excluded.at), count=count+excluded.count`, key, size.At, number); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err == nil {
		_, _ = s.db.Exec(`VACUUM`) // gives the space back; without it the space is only reused
	}
	return i, err
}
