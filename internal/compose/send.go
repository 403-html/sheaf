package compose

import (
	"fmt"
	"slices"

	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

type Sent struct {
	Note  string `json:"note"`            // set if the mail left, but no copy was saved
	Draft int64  `json:"draft,omitempty"` // the saved draft. 0: the server does not tell it
}

func (c *Composer) Send(draft Draft) (*Sent, error) {
	account, mail, old, err := c.compose(draft, false)
	if err != nil {
		return nil, err
	}
	return c.deliver(account, mail, old)
}

func (c *Composer) deliver(account store.Account, mail *mailbox.Mail, old *core.Item) (*Sent, error) {
	res, err := c.send(account, mail)
	if err == nil {
		var to []Contact
		for _, address := range slices.Concat(mail.To, mail.Cc, mail.Bcc) {
			to = append(to, Contact{address.Name, address.Address})
		}
		c.remember(to)
	}
	if err == nil && old != nil && c.drop(old) != nil && res.Note == "" {
		res.Note = "Sent, but the draft is still there"
	}
	return res, err
}

func (c *Composer) SMTP(account store.Account, password string) mailbox.Config {
	sec := account.SMTPSecurity
	if c.Insecure {
		sec = "insecure"
	}
	return mailbox.Config{Host: account.SMTPHost, Port: account.SMTPPort, Security: sec, Username: account.Username, Password: password}
}

func (c *Composer) send(account store.Account, mail *mailbox.Mail) (*Sent, error) {
	raw, err := mail.Build(false)
	if err != nil {
		return nil, err
	}
	password, err := c.Secrets.Get(core.SecretKey(account))
	if err != nil {
		return nil, fmt.Errorf("cannot read the saved password: %w", err)
	}
	if err := mailbox.Send(c.SMTP(account, password), mail, raw); err != nil {
		return nil, fmt.Errorf("Not sent: %w", err)
	}
	// From here the mail is out. A failure must not look like "not sent".
	folder := core.RoleFolder(account, mailbox.RoleSent)
	c.Reader.Mu.Lock()
	defer c.Reader.Mu.Unlock()
	saved := false
	var saveErr error
	err = c.Use(account.ID, func(session *mailbox.Session) error {
		if err := session.Ping(); err != nil && !saved {
			return err
		}
		if session.Gmail() {
			saved = true
		} else if folder != "" && !saved {
			_, _, saveErr = session.Save(folder, raw, false) // no second try: it could save two copies
			saved = saveErr == nil
		}
		return nil
	})
	if err != nil || !saved {
		return &Sent{Note: "Sent, but no copy in the sent folder"}, nil
	}
	return &Sent{}, nil
}
