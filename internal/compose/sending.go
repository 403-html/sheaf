package compose

import (
	"errors"
	"strings"

	"github.com/emersion/go-message/mail"

	"github.com/403-html/sheaf/internal/discover"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

// Sending fills the gaps for accounts from older versions.
func Sending(account store.Account) store.Account {
	if account.SMTPHost == "" {
		account.SMTPHost, account.SMTPPort, account.SMTPSecurity = discover.GuessSMTP(account.Host)
	}
	if account.FromAddr == "" && strings.Contains(account.Username, "@") {
		account.FromAddr = account.Username
	}
	return account
}

func (c *Composer) SetSending(account store.Account) error {
	defer c.Begin()()
	account.SMTPHost, account.FromAddr, account.FromName = strings.ToLower(strings.TrimSpace(account.SMTPHost)), strings.TrimSpace(account.FromAddr), strings.TrimSpace(account.FromName)
	if _, err := mail.ParseAddress(account.FromAddr); err != nil {
		return errors.New("Your address is not valid")
	}
	if account.SMTPHost == "" || strings.ContainsAny(account.SMTPHost, "/: \t") || account.SMTPPort < 1 || account.SMTPPort > 65535 || account.SMTPSecurity != mailbox.TLS && account.SMTPSecurity != mailbox.StartTLS {
		return errors.New("The SMTP server is not valid")
	}
	return c.Store.SetSending(account)
}
