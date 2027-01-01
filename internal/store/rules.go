package store

import (
	"database/sql"
	"time"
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
