package app

import (
	"cmp"
	"errors"
	"slices"

	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

// sync reads the new mails of one account. It returns their number.
func (a *App) sync(account store.Account) (int, error) {
	a.say("%s: connecting", account.Name)
	session, release, err := a.lease(account)
	if err != nil {
		return 0, err
	}
	defer release()
	spam, filed, err := a.foldersToRead(account, session)
	if err != nil {
		return 0, err
	}
	inboxes := append([]string{""}, filed...)
	if err := a.settleOthers(account, session, inboxes); err != nil {
		return 0, err
	}
	count, err := a.syncInboxes(account, session, inboxes)
	if err != nil {
		return count, err
	}
	if err := errors.Join(a.st.DropEmpty(account.ID), a.saveFolders(account, session, spam, filed), a.st.Keep(store.Inbox, account.ID, inboxes), a.st.Keep(store.Spam, account.ID, spam)); err != nil {
		return count, err
	}
	for _, folder := range spam {
		box, err := session.Folder(folder, true)
		if err != nil {
			return count, err
		}
		if _, err = a.fetch(account, session, store.Spam, folder, box); err != nil {
			return count, err
		}
	}
	return count, a.findSpamLinks(account, session)
}

// foldersToRead returns the spam folders, and the folders that belong to the inbox.
func (a *App) foldersToRead(account store.Account, session *mailbox.Session) (spam, filed []string, err error) {
	if spam, err = session.SpamFolders(account.Spam); err != nil {
		return nil, nil, err
	}
	if session.Gmail() {
		filed, err = a.ownLabels(account, session)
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
func (a *App) ownLabels(account store.Account, session *mailbox.Session) ([]string, error) {
	names, err := a.labelsOf(account.ID)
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
func (a *App) settleOthers(account store.Account, session *mailbox.Session, inboxes []string) error {
	open, err := a.st.Unsettled(account.ID)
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
		if err := a.st.Settle(account.ID, store.Left{Folder: source, Validity: box.Validity, All: box.All}); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) syncInboxes(account store.Account, session *mailbox.Session, inboxes []string) (count int, err error) {
	for _, folder := range inboxes {
		box, err := session.Folder(cmp.Or(folder, mailbox.Inbox), true)
		if folder != "" && mailbox.Refused(err) {
			continue // one closed folder must not stop the scan
		}
		if err != nil {
			return count, err
		}
		if err := a.st.Settle(account.ID, store.Left{Folder: folder, Validity: box.Validity, All: box.All}); err != nil {
			return count, err
		}
		found, err := a.fetch(account, session, store.Inbox, folder, box)
		count += found
		if err != nil {
			return count, err
		}
	}
	return count, nil
}
