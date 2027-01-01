package app

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

const (
	maxPort   = 65535
	gmailHost = "imap.gmail.com"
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
	if err := a.secrets.Set(secretKey(account), password); err != nil {
		return "", fmt.Errorf("cannot save the password: %w", err)
	}
	if err := a.st.AddAccount(&account); err != nil {
		return "", errors.Join(err, a.secrets.Delete(secretKey(account)))
	}
	a.rev.Add(1)
	a.index.drop()
	if err := a.st.SetSending(account); err != nil {
		return "", err
	}
	if err := mailbox.CheckSMTP(a.smtp(account, password)); err != nil {
		note = "Reading works. Sending does not: " + err.Error()
	}
	return note, nil
}

func checkAccount(account store.Account, password string) error {
	isSafe := func(security string) bool { return security == mailbox.TLS || security == mailbox.StartTLS }
	switch {
	case account.Host == "" || account.Username == "" || password == "":
		return errors.New("server, user name and password are required")
	case strings.ContainsAny(account.Host, "/: \t") || account.Port < 1 || account.Port > maxPort:
		return errors.New("the server name or the port is not valid")
	case account.Kind != "work" && account.Kind != "private":
		return errors.New("the account type must be work or private")
	case !isSafe(account.Security) || account.SMTPHost != "" && !isSafe(account.SMTPSecurity):
		return errors.New("the connection must use TLS or STARTTLS")
	}
	return nil
}

func (a *App) checkNew(account store.Account) error {
	have, err := a.st.Accounts()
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
		account.SMTPHost, account.SMTPPort, account.SMTPSecurity = guessSMTP(account.Host)
	}
	if account.FromAddr == "" && strings.Contains(account.Username, "@") {
		account.FromAddr = account.Username
	}
}

// firstLogin also tries the full address, because some servers want it although their settings say otherwise.
func (a *App) firstLogin(account *store.Account, password string) (*mailbox.Session, error) {
	session, err := a.dial(*account, password)
	if !errors.Is(err, mailbox.ErrLogin) || strings.Contains(account.Username, "@") || !strings.Contains(account.FromAddr, "@") {
		return session, err
	}
	full := *account
	full.Username = account.FromAddr
	session, fullErr := a.dial(full, password)
	if fullErr != nil {
		return nil, err
	}
	account.Username = full.Username
	return session, nil
}
