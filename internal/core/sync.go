package core

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

const (
	HeaderStep = 200 // mails that a scan reads at once
)

func (c *Core) fetch(account store.Account, session *mailbox.Session, table store.Table, folder string, box *mailbox.Box) (int, error) {
	missing, removed, err := c.Store.Sync(table, account.ID, store.Seen{Folder: folder, Validity: box.Validity, UIDs: box.UIDs, Flagged: box.Flagged, Read: box.Seen})
	if err != nil {
		return 0, err
	}
	if len(missing)+removed > 0 {
		c.Rev.Add(1)
	}
	// The newest mails come first, and the page shows each part at once.
	slices.SortFunc(missing, func(first, second uint32) int { return cmp.Compare(second, first) })
	count := 0
	for chunk := range slices.Chunk(missing, HeaderStep) {
		c.Say("%s: reading %d of %d new mails", account.Name, count, len(missing))
		msgs, err := session.Headers(box, chunk)
		if err != nil {
			return count, err
		}
		for _, msg := range msgs {
			msg.Folder = folder
		}
		if err := c.Store.AddMessages(table, account.ID, msgs); err != nil {
			return count, err
		}
		count += len(msgs)
		c.Rev.Add(1)
		c.Lists.Drop()
	}
	return count, nil
}

// batch collects the accounts to read again after the last step.
type batch struct{ dirty map[int64]store.Account }

// Resync reads the account again. In a batch, this happens once at the end.
func (c *Core) Resync(account store.Account) error {
	if c.batch != nil {
		c.batch.dirty[account.ID] = account
		return nil
	}
	_, err := c.Sync(account)
	return err
}

// StartBatch collects the accounts that the steps change, until endBatch.
func (c *Core) StartBatch() { c.batch = &batch{map[int64]store.Account{}} }

func (c *Core) EndBatch() map[int64]store.Account {
	if c.batch == nil {
		return nil
	}
	dirty := c.batch.dirty
	c.batch = nil
	return dirty
}

func (c *Core) saveFolders(account store.Account, session *mailbox.Session, spam, filed []string) error {
	roles, err := session.Roles()
	if err != nil {
		return err
	}
	list := []store.Folder{}
	for _, role := range roles {
		list = append(list, store.Folder{Name: role.Name, Role: purpose(role, account.Archive, spam), Local: slices.Contains(filed, role.Name)})
	}
	return c.Store.SaveFolderList(account.ID, list)
}

// purpose is the role of a folder. For spam and the archive, the choice of the user counts, not the server.
func purpose(folder mailbox.Role, archive string, spam []string) string {
	switch {
	case slices.Contains(spam, folder.Name):
		return mailbox.RoleSpam
	case folder.Name == archive:
		return mailbox.RoleArchive
	case folder.Role == mailbox.RoleSpam:
		return ""
	}
	return folder.Role
}

// findSpamLinks reads the newest spam mail of each sender that has no
// unsubscribe header, and looks for a link in the text.
func (c *Core) findSpamLinks(account store.Account, session *mailbox.Session) error {
	spam, err := c.Store.Messages(store.Spam)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	total := 0
	for _, msg := range spam { // newest first
		if msg.Account != account.ID || seen[msg.FromAddr] {
			continue
		}
		seen[msg.FromAddr] = true
		if msg.Unsub != "" || msg.DMARCFail || total >= 50 {
			continue
		}
		total++
		c.Say("%s: looking for unsubscribe links in spam", account.Name)
		body, err := session.Read(msg.Folder, msg.UIDValidity, msg.UID)
		if errors.Is(err, mailbox.ErrGone) {
			continue
		}
		if err != nil {
			return err
		}
		link := "-"
		if body.Unsub != "" {
			link = "<" + body.Unsub + ">"
		}
		if err := c.Store.SetUnsub(msg.ID, link); err != nil {
			return err
		}
	}
	if total > 0 {
		c.Rev.Add(1)
	}
	return nil
}

// LabelsOf lists the Gmail labels that the app uses as folders. Other labels do not count:
// their mail is often also in the inbox.
func (c *Core) LabelsOf(acct int64) ([]string, error) {
	prefs, err := c.Store.Prefs()
	if err != nil || prefs[LabelPref(acct)] == "" {
		return nil, err
	}
	return strings.Split(prefs[LabelPref(acct)], "\n"), nil
}

func LabelPref(acct int64) string { return "labels:" + strconv.FormatInt(acct, 10) }

// Sync reads the new mails of one account. It returns their number.
func (c *Core) Sync(account store.Account) (int, error) {
	c.Say("%s: connecting", account.Name)
	session, release, err := c.Lease(account)
	if err != nil {
		return 0, err
	}
	defer release()
	spam, filed, err := c.foldersToRead(account, session)
	if err != nil {
		return 0, err
	}
	inboxes := append([]string{""}, filed...)
	if err := c.settleOthers(account, session, inboxes); err != nil {
		return 0, err
	}
	count, err := c.syncInboxes(account, session, inboxes)
	if err != nil {
		return count, err
	}
	if err := errors.Join(c.Store.DropEmpty(account.ID), c.saveFolders(account, session, spam, filed), c.Store.Keep(store.Inbox, account.ID, inboxes), c.Store.Keep(store.Spam, account.ID, spam)); err != nil {
		return count, err
	}
	for _, folder := range spam {
		box, err := session.Folder(folder, true)
		if err != nil {
			return count, err
		}
		if _, err = c.fetch(account, session, store.Spam, folder, box); err != nil {
			return count, err
		}
	}
	return count, c.findSpamLinks(account, session)
}

// foldersToRead returns the spam folders, and the folders that belong to the inbox.
func (c *Core) foldersToRead(account store.Account, session *mailbox.Session) (spam, filed []string, err error) {
	if spam, err = session.SpamFolders(account.Spam); err != nil {
		return nil, nil, err
	}
	if session.Gmail() {
		filed, err = c.ownLabels(account, session)
		return spam, filed, err
	}
	archive, err := session.FindArchive(account.Archive)
	if err != nil {
		archive = "" // a missing archive must not stop the scan
	}
	filed, err = session.Filed(append(slices.Clone(spam), archive))
	return spam, filed, err
}

// ownLabels are the labels at Gmail that Sheaf made and that are still there.
func (c *Core) ownLabels(account store.Account, session *mailbox.Session) ([]string, error) {
	names, err := c.LabelsOf(account.ID)
	if err != nil {
		return nil, err
	}
	all, err := session.UserFolders(nil)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(names, func(name string) bool { return !slices.Contains(all, name) }), nil
}

// settleOthers finishes moves that a crash or a lost connection left open in folders that no scan reads.
func (c *Core) settleOthers(account store.Account, session *mailbox.Session, inboxes []string) error {
	open, err := c.Store.Unsettled(account.ID)
	if err != nil {
		return err
	}
	for _, source := range open {
		if slices.Contains(inboxes, source) {
			continue
		}
		box, err := session.Folder(source, true)
		if mailbox.Refused(err) {
			box, err = &mailbox.Box{}, nil // the folder is gone, and so are its mails
		}
		if err != nil {
			return err
		}
		if err := c.Store.Settle(account.ID, store.Left{Folder: source, Validity: box.Validity, All: box.All}); err != nil {
			return err
		}
	}
	return nil
}

func (c *Core) syncInboxes(account store.Account, session *mailbox.Session, inboxes []string) (count int, err error) {
	for _, folder := range inboxes {
		box, err := session.Folder(cmp.Or(folder, mailbox.Inbox), true)
		if folder != "" && mailbox.Refused(err) {
			continue // one closed folder must not stop the scan
		}
		if err != nil {
			return count, err
		}
		if err := c.Store.Settle(account.ID, store.Left{Folder: folder, Validity: box.Validity, All: box.All}); err != nil {
			return count, err
		}
		found, err := c.fetch(account, session, store.Inbox, folder, box)
		count += found
		if err != nil {
			return count, err
		}
	}
	return count, nil
}
