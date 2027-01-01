package store

import (
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"time"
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

func (s *Store) ScanResult(id int64, msg string) error {
	_, err := s.db.Exec(`UPDATE accounts SET last_error=?, last_scan=CASE WHEN ?='' THEN ? ELSE last_scan END WHERE id=?`, msg, msg, time.Now().Unix(), id)
	return err
}
