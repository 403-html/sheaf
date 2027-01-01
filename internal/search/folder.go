package search

import (
	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/mailbox"
)

// Folder reads one page of any folder. Nothing is stored.
func (f *Finder) Folder(acct int64, name, query string, offset int) (*core.Page, error) {
	index, err := f.Indexed()
	if err != nil {
		return nil, err
	}
	account, err := f.Account(acct)
	if err != nil {
		return nil, err
	}
	role := ""
	for _, folder := range account.Folders {
		if folder.Name == name {
			role = folder.Role
		}
	}
	found := &core.Page{Items: []*core.Item{}}
	var msgs []*classify.Msg
	f.Reader.Mu.Lock()
	err = f.Use(acct, func(session *mailbox.Session) (err error) {
		msgs, found.Total, err = session.Page(name, query, offset, core.PageOf)
		return
	})
	f.Reader.Mu.Unlock()
	if err != nil {
		return nil, err
	}
	for _, msg := range msgs {
		found.Items = append(found.Items, f.LiveItem(index, account, role, msg))
	}
	return found, nil
}
