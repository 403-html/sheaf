// Package store keeps header data, rules and the undo log in SQLite.
package store

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/403-html/sheaf/internal/classify"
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

// Targets of a move, as saved in batches.trash.
const (
	ToArchive = iota
	ToTrash
	ToSpam
	ToFolder
)

// What a rule or a click does with a mail.
const (
	DoArchive = "archive"
	DoTrash   = "trash"
	DoSpam    = "spam"
	DoKeep    = "keep"
)

// What the user said about a sender: it is safe, or it is not a person.
const (
	MarkChecked   = "checked"
	MarkAutomated = "automated"
)

// Table selects the copy of one mail folder.
type Table string

const (
	Inbox Table = "messages"
	Spam  Table = "spam"
)

// Folder is one mail folder on the server.
type Folder struct {
	Name  string `json:"name"`
	Role  string `json:"role"`  // sent, drafts, trash, archive, spam, or empty
	Local bool   `json:"local"` // a scan copies the headers, so it opens at once
}

type Account struct {
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Kind         string   `json:"kind"`
	Host         string   `json:"host"`
	Port         int      `json:"port"`
	Security     string   `json:"security"` // tls or starttls
	Username     string   `json:"username"`
	Archive      string   `json:"archive"`  // chosen folder, or empty for automatic
	Spam         string   `json:"spam"`     // chosen folders, one per line
	RulesOff     string   `json:"rulesOff"` // folders that no archive rule touches, one per line
	Folders      []Folder `json:"folders"`
	FromName     string   `json:"fromName"`
	FromAddr     string   `json:"fromAddr"`
	SMTPHost     string   `json:"smtpHost"`
	SMTPPort     int      `json:"smtpPort"`
	SMTPSecurity string   `json:"smtpSecurity"`
	LastScan     int64    `json:"lastScan"`
	LastError    string   `json:"lastError"`
}

// Rule applies to one account, or to all accounts when Account is 0.
type Rule struct {
	ID      int64  `json:"id"`
	Account int64  `json:"account"`
	Sender  string `json:"sender"`
	Pattern string `json:"pattern"`
	Action  string `json:"action"` // archive or keep
}

// Sweep moves matching mail from the spam folder to the trash. It never
// touches other folders. Account 0 means all accounts.
type Sweep struct {
	ID      int64  `json:"id"`
	Account int64  `json:"account"`
	Field   string `json:"field"` // sender, domain, name, or any
	Value   string `json:"value"`
	Pattern string `json:"pattern"` // of the subject
}

type Mark struct {
	Kind   string `json:"kind"`
	Sender string `json:"sender"`
	Mark   string `json:"mark"` // checked or automated
	Reason string `json:"reason"`
}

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
	if _, err = db.Exec("PRAGMA busy_timeout=10000; PRAGMA journal_mode=WAL; PRAGMA synchronous=FULL; PRAGMA secure_delete=ON;" + schema); err != nil {
		db.Close()
		return nil, err
	}
	// Databases from older versions miss these columns.
	for _, table := range []Table{Inbox, Spam} {
		for _, column := range []string{"seen INTEGER NOT NULL DEFAULT 1", "spam_flag INTEGER NOT NULL DEFAULT 0", "category TEXT NOT NULL DEFAULT ''", "folder TEXT NOT NULL DEFAULT ''",
			"auth_pass INTEGER NOT NULL DEFAULT 0", "unsub TEXT NOT NULL DEFAULT ''", "unsub_post INTEGER NOT NULL DEFAULT 0"} {
			if _, err = db.Exec("ALTER TABLE " + string(table) + " ADD COLUMN " + column); err != nil && !strings.Contains(err.Error(), "duplicate column") {
				db.Close()
				return nil, err
			}
		}
	}
	// Older versions had rules for labels and for folders.
	if _, err = db.Exec("DELETE FROM rules WHERE sender LIKE 'label:%'; DROP TABLE IF EXISTS filings; DROP TABLE IF EXISTS skips; DROP TABLE IF EXISTS labels"); err != nil {
		db.Close()
		return nil, err
	}
	// Folder choices: empty means automatic, "-" means none.
	for _, column := range []string{"spam TEXT NOT NULL DEFAULT ''", "rules_off TEXT NOT NULL DEFAULT ''", "folders TEXT NOT NULL DEFAULT '[]'", "from_name TEXT NOT NULL DEFAULT ''", "from_addr TEXT NOT NULL DEFAULT ''",
		"smtp_host TEXT NOT NULL DEFAULT ''", "smtp_port INTEGER NOT NULL DEFAULT 465", "smtp_security TEXT NOT NULL DEFAULT 'tls'"} {
		if _, err = db.Exec("ALTER TABLE accounts ADD COLUMN " + column); err != nil && !strings.Contains(err.Error(), "duplicate column") {
			db.Close()
			return nil, err
		}
	}
	if _, err = db.Exec("ALTER TABLE batches ADD COLUMN trash INTEGER NOT NULL DEFAULT 0"); err != nil && !strings.Contains(err.Error(), "duplicate column") {
		db.Close()
		return nil, err
	}
	// The rule that moved the mails, as in Used. Old rows do not have it.
	if _, err = db.Exec("ALTER TABLE batches ADD COLUMN rule TEXT NOT NULL DEFAULT ''"); err != nil && !strings.Contains(err.Error(), "duplicate column") {
		db.Close()
		return nil, err
	}
	// Both mail tables are only a copy. A new header needs a new read.
	var version int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err == nil && version < 1 {
		_, err = db.Exec("DELETE FROM messages; DELETE FROM spam; PRAGMA user_version=2")
	} else if err == nil && version < 2 {
		// Older versions did not decode some sender names.
		_, err = db.Exec("DELETE FROM messages WHERE from_name LIKE '%=?%'; DELETE FROM spam WHERE from_name LIKE '%=?%'; PRAGMA user_version=2")
	}
	if err == nil && version < 3 {
		err = (&Store{db}).tx(func(tx *sql.Tx) error { _, err := tx.Exec(perFolder); return err })
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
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

func (s *Store) Accounts() ([]Account, error) {
	return query(s, func(cursor *sql.Rows, account *Account) error {
		var folders string
		if err := cursor.Scan(&account.ID, &account.Name, &account.Kind, &account.Host, &account.Port, &account.Security, &account.Username, &account.Archive, &account.Spam, &account.RulesOff, &account.LastScan, &account.LastError,
			&folders, &account.FromName, &account.FromAddr, &account.SMTPHost, &account.SMTPPort, &account.SMTPSecurity); err != nil {
			return err
		}
		return json.Unmarshal([]byte(folders), &account.Folders)
	}, `SELECT id,name,kind,host,port,security,username,archive,spam,rules_off,last_scan,last_error,folders,from_name,from_addr,smtp_host,smtp_port,smtp_security FROM accounts ORDER BY id`)
}

func (s *Store) AddAccount(account *Account) error {
	answer, err := s.db.Exec(`INSERT INTO accounts(name,kind,host,port,security,username,archive) VALUES(?,?,?,?,?,?,?)`,
		account.Name, account.Kind, account.Host, account.Port, account.Security, account.Username, account.Archive)
	if err == nil {
		account.ID, err = answer.LastInsertId()
	}
	return err
}

func (s *Store) SaveFolderList(id int64, folders []Folder) error {
	data, err := json.Marshal(folders)
	if err == nil {
		_, err = s.db.Exec(`UPDATE accounts SET folders=? WHERE id=?`, string(data), id)
	}
	return err
}

func (s *Store) RenameAccount(id int64, name string) error {
	_, err := s.db.Exec(`UPDATE accounts SET name=? WHERE id=?`, name, id)
	return err
}

func (s *Store) SetSending(account Account) error {
	_, err := s.db.Exec(`UPDATE accounts SET from_name=?, from_addr=?, smtp_host=?, smtp_port=?, smtp_security=? WHERE id=?`,
		account.FromName, account.FromAddr, account.SMTPHost, account.SMTPPort, account.SMTPSecurity, account.ID)
	return err
}

// Policy returns the built-in rules that the user changed.
func (s *Store) Policy() (classify.Policy, error) {
	type row struct{ name, value string }
	rows, err := query(s, func(cursor *sql.Rows, record *row) error { return cursor.Scan(&record.name, &record.value) }, `SELECT name, value FROM builtins`)
	if err != nil {
		return nil, err
	}
	policy := classify.Policy{}
	for _, record := range rows {
		var builtin classify.Builtin
		if err := json.Unmarshal([]byte(record.value), &builtin); err != nil {
			return nil, err
		}
		policy[record.name] = builtin
	}
	return policy, nil
}

func (s *Store) SetBuiltin(name string, builtin classify.Builtin) error {
	if builtin.IsDefault() {
		return s.ResetBuiltin(name)
	}
	data, err := json.Marshal(builtin)
	if err == nil {
		_, err = s.db.Exec(`INSERT OR REPLACE INTO builtins VALUES(?,?)`, name, string(data))
	}
	return err
}

// ResetBuiltin returns one rule to the default, or all rules for "".
// All rules does not include the groups that the user made.
func (s *Store) ResetBuiltin(name string) error {
	_, err := s.db.Exec(`DELETE FROM builtins WHERE name=? OR ?='' AND name<>'Starred' AND name NOT GLOB 'own[0-9]*'`, name, name)
	return err
}

// Prefs holds small choices of the page. The browser forgets them, because the
// port changes at each start.
func (s *Store) Prefs() (map[string]string, error) {
	rows, err := query(s, func(cursor *sql.Rows, pair *[2]string) error { return cursor.Scan(&pair[0], &pair[1]) }, `SELECT name, value FROM prefs`)
	prefs := map[string]string{}
	for _, pair := range rows {
		prefs[pair[0]] = pair[1]
	}
	return prefs, err
}

func (s *Store) SetPref(name, value string) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO prefs VALUES(?,?)`, name, value)
	return err
}

// Unsubs tells when the user left each sender. The key is "kind\nsender".
func (s *Store) Unsubs() (map[string]int64, error) {
	type row struct {
		key string
		at  int64
	}
	records, err := query(s, func(cursor *sql.Rows, record *row) error { return cursor.Scan(&record.key, &record.at) }, `SELECT kind || char(10) || sender, at FROM unsubs`)
	ids := map[string]int64{}
	for _, record := range records {
		ids[record.key] = record.at
	}
	return ids, err
}

func (s *Store) AddUnsub(kind, sender string) error {
	_, err := s.db.Exec(`INSERT OR REPLACE INTO unsubs VALUES(?,?,?)`, kind, sender, time.Now().Unix())
	return err
}

func (s *Store) RemoveUnsub(kind, sender string) error {
	_, err := s.db.Exec(`DELETE FROM unsubs WHERE kind=? AND sender=?`, kind, sender)
	return err
}

// SetUnsub stores a link from the text of a spam mail. "-" means none.
func (s *Store) SetUnsub(id int64, link string) error {
	_, err := s.db.Exec(`UPDATE spam SET unsub=? WHERE id=?`, link, id)
	return err
}

func (s *Store) SetFolders(id int64, archive, spam, rulesOff string) error {
	_, err := s.db.Exec(`UPDATE accounts SET archive=?, spam=?, rules_off=? WHERE id=?`, archive, spam, rulesOff, id)
	return err
}

// ForgetFolder removes the rules and settings of a folder that is gone.
func (s *Store) ForgetFolder(acct int64, name string) error {
	return s.tx(func(tx *sql.Tx) error {
		var off, list string
		if err := tx.QueryRow(`SELECT rules_off,folders FROM accounts WHERE id=?`, acct).Scan(&off, &list); err != nil {
			return err
		}
		var folders []Folder
		if list != "" {
			if err := json.Unmarshal([]byte(list), &folders); err != nil {
				return err
			}
		}
		data, err := json.Marshal(slices.DeleteFunc(folders, func(folder Folder) bool { return folder.Name == name }))
		if err != nil {
			return err
		}
		left := slices.DeleteFunc(strings.Split(off, "\n"), func(line string) bool { return line == name })
		if _, err := tx.Exec(`UPDATE accounts SET rules_off=?, folders=? WHERE id=?`, strings.Join(left, "\n"), string(data), acct); err != nil {
			return err
		}
		for _, table := range []string{string(Inbox)} {
			if _, err := tx.Exec(`DELETE FROM `+table+` WHERE account_id=? AND folder=?`, acct, name); err != nil {
				return err
			}
		}
		return nil
	})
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

// RemoveAccount also removes the shared data that no other account uses.
func (s *Store) RemoveAccount(id int64) error {
	err := s.tx(func(tx *sql.Tx) error {
		for _, query := range []string{
			`DELETE FROM moves WHERE account_id=?`, `DELETE FROM batches WHERE account_id=?`, `DELETE FROM messages WHERE account_id=?`, `DELETE FROM spam WHERE account_id=?`,
			`DELETE FROM rules WHERE account_id=?`, `DELETE FROM sweeps WHERE account_id=?`, `DELETE FROM members WHERE account_id=?`, `DELETE FROM stays WHERE account_id=?`, `DELETE FROM unsaved WHERE account_id=?`, `DELETE FROM accounts WHERE id=?`} {
			if _, err := tx.Exec(query, id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`DELETE FROM prefs WHERE name IN ('sign:'||?1,'shelf:'||?1,'labels:'||?1,'kept:'||?1)`, id); err != nil {
			return err
		}
		for _, query := range []string{
			`DELETE FROM marks WHERE kind NOT IN (SELECT kind FROM accounts)`, `DELETE FROM unsubs WHERE kind NOT IN (SELECT kind FROM accounts)`,
			`DELETE FROM rules WHERE NOT EXISTS (SELECT 1 FROM accounts)`, `DELETE FROM sweeps WHERE NOT EXISTS (SELECT 1 FROM accounts)`, `DELETE FROM uses WHERE NOT EXISTS (SELECT 1 FROM accounts)`, `DELETE FROM builtins WHERE NOT EXISTS (SELECT 1 FROM accounts)`,
			`DELETE FROM prefs WHERE name='wrote' AND NOT EXISTS (SELECT 1 FROM accounts)`} {
			if _, err := tx.Exec(query); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	// Older versions left removed data in free pages. VACUUM drops them.
	if _, err := s.db.Exec("VACUUM"); err != nil {
		return err
	}
	return s.Tidy()
}

// Tidy empties the write log, which can still hold removed data.
func (s *Store) Tidy() error {
	_, err := s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}

func (s *Store) ScanResult(id int64, msg string) error {
	_, err := s.db.Exec(`UPDATE accounts SET last_error=?, last_scan=CASE WHEN ?='' THEN ? ELSE last_scan END WHERE id=?`, msg, msg, time.Now().Unix(), id)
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

// Sync removes mails that left the inbox and returns the UIDs still unknown.
func (s *Store) Sync(table Table, acct int64, folder string, validity uint32, uids []uint32, flagged, seen map[uint32]bool) (missing []uint32, removed int, err error) {
	err = s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM `+string(table)+` WHERE account_id=? AND folder=? AND uidvalidity<>?`, acct, folder, validity); err != nil {
			return err
		}
		rows, err := tx.Query(`SELECT uid, flagged, seen FROM `+string(table)+` WHERE account_id=? AND folder=?`, acct, folder)
		if err != nil {
			return err
		}
		have := map[uint32][2]bool{}
		for rows.Next() {
			var uid uint32
			var flags [2]bool
			if err := rows.Scan(&uid, &flags[0], &flags[1]); err != nil {
				rows.Close()
				return err
			}
			have[uid] = flags
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, uid := range uids {
			flags, ok := have[uid]
			if !ok {
				missing = append(missing, uid)
				continue
			}
			delete(have, uid)
			if flags != [2]bool{flagged[uid], seen[uid]} {
				if _, err := tx.Exec(`UPDATE `+string(table)+` SET flagged=?, seen=? WHERE account_id=? AND folder=? AND uid=?`, flagged[uid], seen[uid], acct, folder, uid); err != nil {
					return err
				}
			}
		}
		removed = len(have)
		for uid := range have {
			if _, err := tx.Exec(`DELETE FROM `+string(table)+` WHERE account_id=? AND folder=? AND uid=?`, acct, folder, uid); err != nil {
				return err
			}
		}
		return nil
	})
	return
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

func (s *Store) Rules() ([]Rule, error) {
	return query(s, func(cursor *sql.Rows, rule *Rule) error {
		return cursor.Scan(&rule.ID, &rule.Account, &rule.Sender, &rule.Pattern, &rule.Action)
	},
		`SELECT id,account_id,sender,pattern,action FROM rules ORDER BY sender, pattern, account_id`)
}

// SetRule saves a decision. A rule for all accounts replaces account rules.
// With an ID it changes that rule, which keeps its history.
func (s *Store) SetRule(rule Rule) error {
	return s.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM rules WHERE id=? OR sender=? AND pattern=? AND (account_id=? OR ?=0)`, rule.ID, rule.Sender, rule.Pattern, rule.Account, rule.Account); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO rules(id,account_id,sender,pattern,action,at) VALUES(NULLIF(?,0),?,?,?,?,?)`, rule.ID, rule.Account, rule.Sender, rule.Pattern, rule.Action, time.Now().Unix())
		return err
	})
}

func (s *Store) DeleteRule(id int64) error {
	_, err := s.db.Exec(`DELETE FROM rules WHERE id=?`, id)
	return err
}

func (s *Store) Sweeps() ([]Sweep, error) {
	return query(s, func(cursor *sql.Rows, sweep *Sweep) error {
		return cursor.Scan(&sweep.ID, &sweep.Account, &sweep.Field, &sweep.Value, &sweep.Pattern)
	},
		`SELECT id,account_id,field,value,pattern FROM sweeps ORDER BY id`)
}

func (s *Store) AddSweep(sweep Sweep) error {
	if sweep.ID != 0 { // a change of this rule
		_, err := s.db.Exec(`INSERT OR REPLACE INTO sweeps(id,account_id,field,value,pattern,at) VALUES(?,?,?,?,?,?)`, sweep.ID, sweep.Account, sweep.Field, sweep.Value, sweep.Pattern, time.Now().Unix())
		return err
	}
	_, err := s.db.Exec(`INSERT OR IGNORE INTO sweeps(account_id,field,value,pattern,at) VALUES(?,?,?,?,?)`, sweep.Account, sweep.Field, sweep.Value, sweep.Pattern, time.Now().Unix())
	return err
}

func (s *Store) DeleteSweep(id int64) error {
	_, err := s.db.Exec(`DELETE FROM sweeps WHERE id=?`, id)
	return err
}

func (s *Store) Marks() ([]Mark, error) {
	return query(s, func(cursor *sql.Rows, mark *Mark) error {
		return cursor.Scan(&mark.Kind, &mark.Sender, &mark.Mark, &mark.Reason)
	}, `SELECT kind,sender,mark,reason FROM marks`)
}

func (s *Store) AddMarks(marks []Mark) error {
	return s.tx(func(tx *sql.Tx) error {
		for _, mark := range marks {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO marks VALUES(?,?,?,?)`, mark.Kind, mark.Sender, mark.Mark, mark.Reason); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) RemoveMark(kind, sender, mark string) error {
	_, err := s.db.Exec(`DELETE FROM marks WHERE kind=? AND sender=? AND mark=?`, kind, sender, mark)
	return err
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

// Settle resolves pending moves of one folder. Mails still in it did not move.
func (s *Store) Settle(acct int64, src string, validity uint32, all map[uint32]bool, destValid uint32, dest map[uint32]uint32) error {
	return s.tx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT id, src_uidvalidity, src_uid FROM moves WHERE account_id=? AND src=? AND state='pending'`, acct, src)
		if err != nil {
			return err
		}
		type p struct {
			id         int64
			valid, uid uint32
		}
		var pairs []p
		for rows.Next() {
			var pair p
			if err := rows.Scan(&pair.id, &pair.valid, &pair.uid); err != nil {
				rows.Close()
				return err
			}
			pairs = append(pairs, pair)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, pair := range pairs {
			if pair.valid == validity && all[pair.uid] {
				_, err = tx.Exec(`DELETE FROM moves WHERE id=?`, pair.id)
			} else {
				if _, err = tx.Exec(`UPDATE moves SET state='done', dest_uidvalidity=?, dest_uid=? WHERE id=?`, destValid, dest[pair.uid], pair.id); err == nil {
					for _, table := range []Table{Inbox, Spam} {
						if _, err = tx.Exec(`DELETE FROM `+string(table)+` WHERE account_id=? AND folder=? AND uidvalidity=? AND uid=?`, acct, src, pair.valid, pair.uid); err != nil {
							break
						}
					}
				}
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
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

// Join puts single mails in a group of the user.
func (s *Store) Join(acct int64, ids []string, group string) error {
	return s.tx(func(tx *sql.Tx) error {
		for _, id := range ids {
			if _, err := tx.Exec(`INSERT OR REPLACE INTO members VALUES(?,?,?)`, acct, id, group); err != nil {
				return err
			}
		}
		return nil
	})
}

// Disband forgets the single mails of a group.
func (s *Store) Disband(group string) error {
	_, err := s.db.Exec(`DELETE FROM members WHERE name=?`, group)
	return err
}

// MailKey names one mail of one account.
func MailKey(acct int64, messageID string) string {
	return strconv.FormatInt(acct, 10) + " " + messageID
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
