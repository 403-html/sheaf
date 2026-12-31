package app

import (
	"errors"
	"slices"

	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

var errFolder = errors.New("Choose a folder of this account")

func (a *App) checkFolder(id int64, name string) (store.Account, error) {
	ac, err := a.account(id)
	if err == nil && !slices.ContainsFunc(ac.Folders, func(f store.Folder) bool { return f.Name == name && f.Role == "" }) {
		err = errFolder
	}
	return ac, err
}

// wholeFolder reads all mails of a folder, and their ids.
func wholeFolder(s *mailbox.Session, acct int64, name string) (j job, ids []string, err error) {
	box, err := s.Folder(name, true)
	if err != nil {
		return j, nil, err
	}
	j = job{title: name, all: true}
	for c := range slices.Chunk(box.UIDs, 200) {
		ms, err := s.Headers(box, c)
		if err != nil {
			return j, nil, err
		}
		for _, m := range ms {
			m.Account, m.Folder = acct, name
			if m.MessageID != "" {
				ids = append(ids, m.MessageID)
			}
		}
		j.msgs = append(j.msgs, ms...)
	}
	return j, ids, nil
}
