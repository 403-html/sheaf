package store

import (
	"database/sql"
)

// Unsaved is a mail that could not be sent, and that the server did not take as a draft yet.
type Unsaved struct {
	ID  int64
	Raw []byte
}

// AddUnsaved keeps a whole mail until the server takes it.
func (s *Store) AddUnsaved(account int64, raw []byte) error {
	_, err := s.db.Exec(`INSERT INTO unsaved(account_id,raw) VALUES(?,?)`, account, raw)
	return err
}

func (s *Store) Unsaved(account int64) ([]Unsaved, error) {
	return query(s, func(cursor *sql.Rows, mail *Unsaved) error { return cursor.Scan(&mail.ID, &mail.Raw) }, `SELECT id,raw FROM unsaved WHERE account_id=? ORDER BY id`, account)
}

func (s *Store) DropUnsaved(id int64) error {
	_, err := s.db.Exec(`DELETE FROM unsaved WHERE id=?`, id)
	return err
}
