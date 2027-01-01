package store

import (
	"database/sql"
	"encoding/json"
	"time"

	"github.com/403-html/sheaf/internal/classify"
)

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

// Disband forgets the single mails of a group.
func (s *Store) Disband(group string) error {
	_, err := s.db.Exec(`DELETE FROM members WHERE name=?`, group)
	return err
}
