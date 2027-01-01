package app

import (
	"errors"
	"slices"

	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

var errFolder = errors.New("Choose a folder of this account")

func (a *App) checkFolder(id int64, name string) (store.Account, error) {
	account, err := a.account(id)
	if err == nil && !slices.ContainsFunc(account.Folders, func(folder store.Folder) bool { return folder.Name == name && folder.Role == "" }) {
		err = errFolder
	}
	return account, err
}

// wholeFolder reads all mails of a folder, and their ids.
func wholeFolder(session *mailbox.Session, acct int64, name string) (todo job, ids []string, err error) {
	box, err := session.Folder(name, true)
	if err != nil {
		return todo, nil, err
	}
	todo = job{title: name, all: true}
	for chunk := range slices.Chunk(box.UIDs, headerStep) {
		msgs, err := session.Headers(box, chunk)
		if err != nil {
			return todo, nil, err
		}
		for _, msg := range msgs {
			msg.Account, msg.Folder = acct, name
			if msg.MessageID != "" {
				ids = append(ids, msg.MessageID)
			}
		}
		todo.msgs = append(todo.msgs, msgs...)
	}
	return todo, ids, nil
}
