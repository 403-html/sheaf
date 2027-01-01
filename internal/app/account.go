package app

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/discover"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

const (
	gmailHost = "imap.gmail.com"
	maxName   = 30
)

var errKnown = errors.New("this account is already in the list")

// AddAccount tests the login before it saves anything. The note is set if
// reading works, but sending does not.
func (a *App) AddAccount(account store.Account, password string) (note string, err error) {
	// No lock here: the first scan of a big mailbox can take minutes.
	account.Name, account.Host, account.Username = strings.TrimSpace(account.Name), strings.ToLower(strings.TrimSpace(account.Host)), strings.TrimSpace(account.Username)
	if err := checkAccount(account, password); err != nil {
		return "", err
	}
	account.Name = cmp.Or(account.Name, account.Username)
	if err := a.checkNew(account); err != nil {
		return "", err
	}
	if account.Host == gmailHost {
		password = strings.ReplaceAll(password, " ", "") // Google shows the app password with spaces
	}
	fillSending(&account)
	session, err := a.firstLogin(&account, password)
	if err != nil {
		return "", err
	}
	defer session.Close()
	if err := a.checkNew(account); err != nil {
		return "", err
	}
	if err := session.CanMove(); err != nil {
		return "", err
	}
	if err := a.Secrets.Set(core.SecretKey(account), password); err != nil {
		return "", fmt.Errorf("cannot save the password: %w", err)
	}
	if err := a.Store.AddAccount(&account); err != nil {
		return "", errors.Join(err, a.Secrets.Delete(core.SecretKey(account)))
	}
	a.Rev.Add(1)
	a.Lists.Drop()
	if err := a.Store.SetSending(account); err != nil {
		return "", err
	}
	if err := mailbox.CheckSMTP(a.SMTP(account, password)); err != nil {
		note = "Reading works. Sending does not: " + err.Error()
	}
	return note, nil
}

func checkAccount(account store.Account, password string) error {
	isSafe := func(security string) bool { return security == mailbox.TLS || security == mailbox.StartTLS }
	switch {
	case account.Host == "" || account.Username == "" || password == "":
		return errors.New("server, user name and password are required")
	case strings.ContainsAny(account.Host, "/: \t") || account.Port < 1 || account.Port > discover.MaxPort:
		return errors.New("the server name or the port is not valid")
	case account.Kind != "work" && account.Kind != "private":
		return errors.New("the account type must be work or private")
	case !isSafe(account.Security) || account.SMTPHost != "" && !isSafe(account.SMTPSecurity):
		return errors.New("the connection must use TLS or STARTTLS")
	}
	return nil
}

func (a *App) checkNew(account store.Account) error {
	have, err := a.Store.Accounts()
	if err == nil && slices.ContainsFunc(have, func(known store.Account) bool {
		return known.Host == account.Host && known.Username == account.Username
	}) {
		return errKnown
	}
	return err
}

// fillSending guesses what the user did not write about sending.
func fillSending(account *store.Account) {
	account.SMTPHost, account.FromAddr = strings.ToLower(strings.TrimSpace(account.SMTPHost)), strings.TrimSpace(account.FromAddr)
	if account.SMTPHost == "" {
		account.SMTPHost, account.SMTPPort, account.SMTPSecurity = discover.GuessSMTP(account.Host)
	}
	if account.FromAddr == "" && strings.Contains(account.Username, "@") {
		account.FromAddr = account.Username
	}
}

// firstLogin also tries the full address, because some servers want it although their settings say otherwise.
func (a *App) firstLogin(account *store.Account, password string) (*mailbox.Session, error) {
	session, err := a.Dial(*account, password)
	if !errors.Is(err, mailbox.ErrLogin) || strings.Contains(account.Username, "@") || !strings.Contains(account.FromAddr, "@") {
		return session, err
	}
	full := *account
	full.Username = account.FromAddr
	session, fullErr := a.Dial(full, password)
	if fullErr != nil {
		return nil, err
	}
	account.Username = full.Username
	return session, nil
}

func (a *App) RemoveAccount(id int64) error {
	defer a.Begin()()
	account, err := a.Account(id)
	if err != nil {
		return err
	}
	a.HangUp()
	a.Reader.Close(id)
	a.Threads.Close(id)
	a.Live.Forget(id)
	a.UnwatchOne(id)
	if err := a.Store.RemoveAccount(id); err != nil {
		return err
	}
	if err := a.Secrets.Delete(core.SecretKey(account)); err != nil {
		return fmt.Errorf("the account is removed, but its password is still saved: %w", err)
	}
	return nil
}

// Folders is the folder setup of one account.
type Folders struct {
	ID      int64    `json:"id"`
	All     []string `json:"all"`
	Archive string   `json:"archive"`
	Spam    []string `json:"spam"`
	// RulesOff lists the folders that no archive rule touches.
	RulesOff []string `json:"rulesOff"`
}

func (a *App) Folders(id int64) (*Folders, error) {
	account, err := a.Account(id)
	if err != nil {
		return nil, err
	}
	folders := &Folders{ID: id, RulesOff: strings.FieldsFunc(account.RulesOff, func(char rune) bool { return char == '\n' })}
	a.Reader.Mu.Lock()
	defer a.Reader.Mu.Unlock()
	err = a.Use(id, func(session *mailbox.Session) (err error) {
		if folders.All, err = session.Folders(); err != nil {
			return
		}
		if folders.Spam, err = session.SpamFolders(account.Spam); err != nil {
			return
		}
		folders.Archive = account.Archive
		if folders.Archive == "" {
			folders.Archive, err = session.FindArchive("")
		}
		return
	})
	if folders.Spam == nil {
		folders.Spam = []string{}
	}
	return folders, err
}

// SetFolders saves which folders are the archive and spam.
func (a *App) SetFolders(folders Folders) error {
	defer a.Begin()()
	if slices.Contains(folders.Spam, folders.Archive) || slices.Contains(folders.Spam, mailbox.Inbox) || folders.Archive == mailbox.Inbox {
		return errors.New("Spam, archive and inbox must be different folders")
	}
	spam := strings.Join(folders.Spam, "\n")
	if spam == "" {
		spam = "-"
	}
	return a.Store.SetFolders(folders.ID, folders.Archive, spam, strings.Join(folders.RulesOff, "\n"))
}

// Rejoin forgets that the user left a sender. The sender shows again in Unsubscribe.
func (a *App) Rejoin(kind, sender string) error {
	defer a.Begin()()
	return a.Store.RemoveUnsub(kind, sender)
}

// RenameAccount changes only the name that the page shows.
func (a *App) RenameAccount(id int64, name string) error {
	defer a.Begin()()
	if _, err := a.Account(id); err != nil {
		return err
	}
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return errors.New("Enter a name")
	}
	if len([]rune(name)) > maxName {
		return errors.New("Use a name with at most 30 characters")
	}
	return a.Store.RenameAccount(id, name)
}
