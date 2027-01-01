package app

import (
	"slices"
	"strings"

	"github.com/403-html/sheaf/internal/store"
)

// FolderEdit names a new folder and its parent.
type FolderEdit struct {
	Account  int64
	Name, To string
}

// MakeFolder makes a folder of the user and returns its full name.
func (a *App) MakeFolder(edit FolderEdit) (string, error) {
	defer a.begin()()
	account, err := a.account(edit.Account)
	if err == nil && edit.Name != "" {
		_, err = a.checkFolder(edit.Account, edit.Name)
	}
	if err != nil {
		return "", err
	}
	session, release, err := a.lease(account)
	if err != nil {
		return "", err
	}
	defer release()
	name, err := session.CreateFolder(edit.Name, strings.TrimSpace(edit.To))
	if err != nil {
		return "", err
	}
	return name, a.st.SaveFolderList(account.ID, append(slices.Clone(account.Folders), store.Folder{Name: name, Local: true}))
}
