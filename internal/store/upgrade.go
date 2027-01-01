package store

import (
	"database/sql"
	"strings"
)

// Columns that databases of older versions miss. An empty folder choice means automatic, "-" means none.
// The rule of a batch is the one that moved the mails, as in Used.
var (
	mailColumns = []string{
		"seen INTEGER NOT NULL DEFAULT 1", "spam_flag INTEGER NOT NULL DEFAULT 0", "category TEXT NOT NULL DEFAULT ''", "folder TEXT NOT NULL DEFAULT ''",
		"auth_pass INTEGER NOT NULL DEFAULT 0", "unsub TEXT NOT NULL DEFAULT ''", "unsub_post INTEGER NOT NULL DEFAULT 0",
	}
	accountColumns = []string{
		"spam TEXT NOT NULL DEFAULT ''", "rules_off TEXT NOT NULL DEFAULT ''", "folders TEXT NOT NULL DEFAULT '[]'", "from_name TEXT NOT NULL DEFAULT ''", "from_addr TEXT NOT NULL DEFAULT ''",
		"smtp_host TEXT NOT NULL DEFAULT ''", "smtp_port INTEGER NOT NULL DEFAULT 465", "smtp_security TEXT NOT NULL DEFAULT 'tls'",
	}
	batchColumns = []string{"trash INTEGER NOT NULL DEFAULT 0", "rule TEXT NOT NULL DEFAULT ''"}
)

// upgrade makes the tables, and brings the ones of an older version up to date.
func (s *Store) upgrade() error {
	if _, err := s.db.Exec("PRAGMA busy_timeout=10000; PRAGMA journal_mode=WAL; PRAGMA synchronous=FULL; PRAGMA secure_delete=ON;" + schema); err != nil {
		return err
	}
	// Older versions had rules for labels and for folders.
	if _, err := s.db.Exec("DELETE FROM rules WHERE sender LIKE 'label:%'; DROP TABLE IF EXISTS filings; DROP TABLE IF EXISTS skips; DROP TABLE IF EXISTS labels"); err != nil {
		return err
	}
	for _, missing := range []struct {
		table   string
		columns []string
	}{{string(Inbox), mailColumns}, {string(Spam), mailColumns}, {"accounts", accountColumns}, {"batches", batchColumns}} {
		if err := s.addColumns(missing.table, missing.columns); err != nil {
			return err
		}
	}
	return s.renew()
}

func (s *Store) addColumns(table string, columns []string) error {
	for _, column := range columns {
		if _, err := s.db.Exec("ALTER TABLE " + table + " ADD COLUMN " + column); err != nil && !strings.Contains(err.Error(), "duplicate column") {
			return err
		}
	}
	return nil
}

// The user_version of the database.
const (
	fullHeaders = 1 // all headers that the sorting needs
	goodNames   = 2 // the names of all senders are decoded
	byFolder    = 3 // a mail is known by its folder too
)

// renew removes old copies of mail. Both mail tables are only a copy, so the next scan reads them again.
func (s *Store) renew() error {
	var version int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	old := ""
	switch {
	case version < fullHeaders:
		old = "DELETE FROM messages; DELETE FROM spam; PRAGMA user_version=2"
	case version < goodNames:
		old = "DELETE FROM messages WHERE from_name LIKE '%=?%'; DELETE FROM spam WHERE from_name LIKE '%=?%'; PRAGMA user_version=2"
	}
	if _, err := s.db.Exec(old); err != nil {
		return err
	}
	if version >= byFolder {
		return nil
	}
	return s.tx(func(tx *sql.Tx) error { _, err := tx.Exec(perFolder); return err })
}
