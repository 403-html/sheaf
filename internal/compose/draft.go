package compose

import (
	"cmp"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/emersion/go-message/mail"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

type Draft struct {
	Account int64          `json:"account"`
	To      string         `json:"to"`
	Cc      string         `json:"cc"`
	Bcc     string         `json:"bcc"`
	Subject string         `json:"subject"`
	Text    string         `json:"text"`
	ReplyTo int64          `json:"replyTo"` // the mail that this one answers
	Draft   int64          `json:"draft"`   // the saved draft that this one replaces
	Keep    []int          `json:"keep"`    // the files of Draft that stay
	Forward int64          `json:"forward"` // the mail that gives the files of Take
	Take    []int          `json:"take"`
	Files   []mailbox.File `json:"-"`
}

// maxFiles keeps a mail with files below the limit of most servers.
const maxFiles = 20 << 20

// compose makes the mail. It returns the old draft that this mail replaces, if any.
func keepFiles(mail *mailbox.Mail, body *mailbox.Body, keep []int) error {
	for _, i := range keep {
		if body.Cut || i < 0 || i >= len(body.Files) {
			return errors.New("A file of the old mail is missing")
		}
		mail.Files = append(mail.Files, body.Files[i])
	}
	return nil
}

// compose builds the mail. For a saved draft, it also returns the old one, which the new one replaces.
func (c *Composer) compose(source Draft, draft bool) (account store.Account, built *mailbox.Mail, old *core.Item, err error) {
	if account, err = c.Account(source.Account); err != nil {
		return account, nil, nil, err
	}
	account = Sending(account)
	built = &mailbox.Mail{From: &mail.Address{Name: account.FromName, Address: account.FromAddr}, Subject: source.Subject, Text: source.Text}
	if account.FromAddr == "" {
		return account, nil, nil, errors.New("Set your address in Accounts first")
	}
	if err = address(built, source); err != nil {
		return account, nil, nil, err
	}
	if len(built.To) == 0 && !draft {
		return account, nil, nil, errors.New("Add an address")
	}
	if source.Draft != 0 {
		if old, err = c.continueDraft(built, source, account); err != nil {
			return account, nil, nil, err
		}
	}
	if err = c.attach(built, source); err != nil {
		return account, nil, nil, err
	}
	if source.ReplyTo != 0 {
		// If the first mail is gone, the reply still goes out, without a thread.
		if _, body, err := c.Read(source.ReplyTo); err == nil {
			built.InReplyTo, built.References = body.MessageID, body.References
		}
	}
	return account, built, old, nil
}

// address reads the three address fields. Commas and semicolons both work.
func address(built *mailbox.Mail, source Draft) (err error) {
	for _, field := range []struct {
		in  string
		out *[]*mail.Address
	}{{source.To, &built.To}, {source.Cc, &built.Cc}, {source.Bcc, &built.Bcc}} {
		input := strings.Trim(strings.ReplaceAll(field.in, ";", ","), " ,")
		if input == "" {
			continue
		}
		if *field.out, err = mail.ParseAddressList(input); err != nil {
			return fmt.Errorf("This address is not valid: %s", input)
		}
	}
	return nil
}

// continueDraft takes the thread and the files of a saved draft.
func (c *Composer) continueDraft(built *mailbox.Mail, source Draft, account store.Account) (*core.Item, error) {
	item, body, err := c.Read(source.Draft)
	if err != nil {
		return nil, err
	}
	if item.Account != account.ID || core.FolderOf(item) != core.RoleFolder(account, mailbox.RoleDrafts) {
		return nil, errors.New("This mail is not a draft")
	}
	built.InReplyTo, built.References = body.InReplyTo, body.References
	return item, keepFiles(built, body, source.Keep)
}

// attach adds the files of a forwarded mail, and the new ones.
func (c *Composer) attach(built *mailbox.Mail, source Draft) error {
	if len(source.Take) > 0 {
		_, body, err := c.Read(source.Forward)
		if err != nil {
			return err
		}
		if err = keepFiles(built, body, source.Take); err != nil {
			return err
		}
	}
	built.Files = append(built.Files, source.Files...)
	size := 0
	for _, file := range built.Files {
		size += len(file.Data)
	}
	if size > maxFiles {
		return errors.New("The files are too big. The limit is 20 MB")
	}
	return nil
}

// SaveDraft stores the mail in the drafts folder of the server. The old copy goes to the trash.
func (c *Composer) SaveDraft(draft Draft) (*Sent, error) {
	account, mail, old, err := c.compose(draft, true)
	if err != nil {
		return nil, err
	}
	folder := core.RoleFolder(account, mailbox.RoleDrafts)
	if folder == "" {
		return nil, errors.New("This account has no drafts folder")
	}
	raw, err := mail.Build(true)
	if err != nil {
		return nil, err
	}
	c.Reader.Mu.Lock()
	var saveErr error
	var valid, uid uint32
	err = c.Use(account.ID, func(session *mailbox.Session) error {
		if err := session.Ping(); err != nil {
			return err // a new connection, and then one more try
		}
		if valid, uid, saveErr = session.Save(folder, raw, true); saveErr == nil && uid == 0 {
			valid, uid, _ = session.Locate(folder, mail.ID)
		}
		return nil
	})
	c.Reader.Mu.Unlock()
	if err = cmp.Or(err, saveErr); err != nil {
		return nil, fmt.Errorf("Draft not saved: %w", err)
	}
	res := &Sent{}
	if uid != 0 {
		item := &core.Item{Account: account.ID, Group: groups.Other, Subject: mail.Subject, Date: time.Now().Unix(), Seen: true, Msg: &classify.Msg{Account: account.ID, Folder: folder, UIDValidity: valid, UID: uid}}
		c.Live.Add(item)
		res.Draft = item.ID
	}
	if old != nil && c.drop(old) != nil {
		res.Note = "Saved, but the old draft is still there"
	}
	return res, nil
}

// DropDraft moves a draft to the trash.
func (c *Composer) DropDraft(id int64) error {
	item, _, err := c.Read(id)
	if err != nil {
		return err
	}
	account, err := c.Account(item.Account)
	if err != nil {
		return err
	}
	if core.FolderOf(item) != core.RoleFolder(account, mailbox.RoleDrafts) {
		return errors.New("This mail is not a draft")
	}
	return c.drop(item)
}

func (c *Composer) drop(item *core.Item) error {
	c.Reader.Mu.Lock()
	defer c.Reader.Mu.Unlock()
	return c.Use(item.Account, func(session *mailbox.Session) error {
		return session.Drop(core.FolderOf(item), item.Msg.UIDValidity, item.Msg.UID)
	})
}
