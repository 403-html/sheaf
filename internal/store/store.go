// Package store keeps header data, rules and the undo log in SQLite.
package store

import (
	"database/sql"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS accounts(
 id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, kind TEXT NOT NULL, host TEXT NOT NULL, port INTEGER NOT NULL,
 security TEXT NOT NULL, username TEXT NOT NULL, archive TEXT NOT NULL DEFAULT '', last_scan INTEGER NOT NULL DEFAULT 0,
 last_error TEXT NOT NULL DEFAULT '', UNIQUE(host, username));
CREATE TABLE IF NOT EXISTS messages(
 id INTEGER PRIMARY KEY AUTOINCREMENT, account_id INTEGER NOT NULL, uidvalidity INTEGER NOT NULL, uid INTEGER NOT NULL,
 message_id TEXT NOT NULL, from_name TEXT NOT NULL, from_addr TEXT NOT NULL, many_from INTEGER NOT NULL, subject TEXT NOT NULL,
 date INTEGER NOT NULL, flagged INTEGER NOT NULL, auto TEXT NOT NULL, list_unsub INTEGER NOT NULL, list_post INTEGER NOT NULL,
 dmarc_fail INTEGER NOT NULL, UNIQUE(account_id, uidvalidity, uid));
CREATE TABLE IF NOT EXISTS spam(
 id INTEGER PRIMARY KEY AUTOINCREMENT, account_id INTEGER NOT NULL, uidvalidity INTEGER NOT NULL, uid INTEGER NOT NULL,
 message_id TEXT NOT NULL, from_name TEXT NOT NULL, from_addr TEXT NOT NULL, many_from INTEGER NOT NULL, subject TEXT NOT NULL,
 date INTEGER NOT NULL, flagged INTEGER NOT NULL, auto TEXT NOT NULL, list_unsub INTEGER NOT NULL, list_post INTEGER NOT NULL,
 dmarc_fail INTEGER NOT NULL, folder TEXT NOT NULL, UNIQUE(account_id, folder, uidvalidity, uid));
CREATE TABLE IF NOT EXISTS rules(
 id INTEGER PRIMARY KEY AUTOINCREMENT, account_id INTEGER NOT NULL, sender TEXT NOT NULL, pattern TEXT NOT NULL,
 action TEXT NOT NULL, at INTEGER NOT NULL, UNIQUE(account_id, sender, pattern));
CREATE TABLE IF NOT EXISTS marks(
 kind TEXT NOT NULL, sender TEXT NOT NULL, mark TEXT NOT NULL, reason TEXT NOT NULL, PRIMARY KEY(kind, sender, mark, reason));
CREATE TABLE IF NOT EXISTS builtins(name TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS sweeps(
 id INTEGER PRIMARY KEY AUTOINCREMENT, account_id INTEGER NOT NULL, field TEXT NOT NULL, value TEXT NOT NULL, pattern TEXT NOT NULL,
 at INTEGER NOT NULL, UNIQUE(account_id, field, value, pattern));
CREATE TABLE IF NOT EXISTS prefs(name TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS unsubs(
 kind TEXT NOT NULL, sender TEXT NOT NULL, at INTEGER NOT NULL, PRIMARY KEY(kind, sender));
CREATE TABLE IF NOT EXISTS members(
 account_id INTEGER NOT NULL, message_id TEXT NOT NULL, name TEXT NOT NULL, PRIMARY KEY(account_id, message_id));
CREATE TABLE IF NOT EXISTS stays(
 account_id INTEGER NOT NULL, message_id TEXT NOT NULL, PRIMARY KEY(account_id, message_id));
CREATE TABLE IF NOT EXISTS unsaved(
 id INTEGER PRIMARY KEY AUTOINCREMENT, account_id INTEGER NOT NULL, raw BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS uses(
 key TEXT PRIMARY KEY, at INTEGER NOT NULL, count INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS batches(
 id INTEGER PRIMARY KEY AUTOINCREMENT, account_id INTEGER NOT NULL, title TEXT NOT NULL, automatic INTEGER NOT NULL, at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS moves(
 id INTEGER PRIMARY KEY AUTOINCREMENT, batch_id INTEGER NOT NULL, account_id INTEGER NOT NULL, message_id TEXT NOT NULL,
 src_uidvalidity INTEGER NOT NULL, src_uid INTEGER NOT NULL, folder TEXT NOT NULL, dest_uidvalidity INTEGER NOT NULL DEFAULT 0,
 dest_uid INTEGER NOT NULL DEFAULT 0, state TEXT NOT NULL, UNIQUE(account_id, src_uidvalidity, src_uid));
CREATE INDEX IF NOT EXISTS moves_batch ON moves(batch_id);
CREATE INDEX IF NOT EXISTS moves_state ON moves(account_id, state);
`

// Two folders can use the same UIDs, so the folder is part of the key.
// The empty folder is the inbox. All rows and their ids stay.
const perFolder = `
CREATE TABLE messages3(
 id INTEGER PRIMARY KEY AUTOINCREMENT, account_id INTEGER NOT NULL, uidvalidity INTEGER NOT NULL, uid INTEGER NOT NULL,
 message_id TEXT NOT NULL, from_name TEXT NOT NULL, from_addr TEXT NOT NULL, many_from INTEGER NOT NULL, subject TEXT NOT NULL,
 date INTEGER NOT NULL, flagged INTEGER NOT NULL, auto TEXT NOT NULL, list_unsub INTEGER NOT NULL, list_post INTEGER NOT NULL,
 dmarc_fail INTEGER NOT NULL, seen INTEGER NOT NULL DEFAULT 1, spam_flag INTEGER NOT NULL DEFAULT 0, category TEXT NOT NULL DEFAULT '',
 folder TEXT NOT NULL DEFAULT '', auth_pass INTEGER NOT NULL DEFAULT 0, unsub TEXT NOT NULL DEFAULT '', unsub_post INTEGER NOT NULL DEFAULT 0,
 UNIQUE(account_id, folder, uidvalidity, uid));
INSERT INTO messages3(id,account_id,uidvalidity,uid,message_id,from_name,from_addr,many_from,subject,date,flagged,auto,list_unsub,list_post,dmarc_fail,seen,spam_flag,category,folder,auth_pass,unsub,unsub_post)
 SELECT id,account_id,uidvalidity,uid,message_id,from_name,from_addr,many_from,subject,date,flagged,auto,list_unsub,list_post,dmarc_fail,seen,spam_flag,category,folder,auth_pass,unsub,unsub_post FROM messages;
DROP TABLE messages;
ALTER TABLE messages3 RENAME TO messages;
CREATE TABLE moves3(
 id INTEGER PRIMARY KEY AUTOINCREMENT, batch_id INTEGER NOT NULL, account_id INTEGER NOT NULL, message_id TEXT NOT NULL,
 src TEXT NOT NULL DEFAULT '', src_uidvalidity INTEGER NOT NULL, src_uid INTEGER NOT NULL, folder TEXT NOT NULL, dest_uidvalidity INTEGER NOT NULL DEFAULT 0,
 dest_uid INTEGER NOT NULL DEFAULT 0, state TEXT NOT NULL, UNIQUE(account_id, src, src_uidvalidity, src_uid));
INSERT INTO moves3(id,batch_id,account_id,message_id,src_uidvalidity,src_uid,folder,dest_uidvalidity,dest_uid,state)
 SELECT id,batch_id,account_id,message_id,src_uidvalidity,src_uid,folder,dest_uidvalidity,dest_uid,state FROM moves;
DROP TABLE moves;
ALTER TABLE moves3 RENAME TO moves;
CREATE INDEX moves_batch ON moves(batch_id);
CREATE INDEX moves_state ON moves(account_id, state);
PRAGMA user_version=3;
`

type Store struct{ db *sql.DB }

// Open creates the file with access for the current user only.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	file.Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	store := &Store{db}
	if err := store.upgrade(); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) tx(work func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := work(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func query[T any](storage *Store, scan func(*sql.Rows, *T) error, statement string, args ...any) ([]T, error) {
	rows, err := storage.db.Query(statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		var value T
		if err := scan(rows, &value); err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, rows.Err()
}

// Tidy empties the write log, which can still hold removed data.
func (s *Store) Tidy() error {
	_, err := s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}
