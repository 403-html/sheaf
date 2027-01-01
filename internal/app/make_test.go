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

// makeFolder makes a folder of the user and returns its full name.
func makeFolder(engine *App, edit FolderEdit) (string, error) {
	defer engine.begin()()
	account, err := engine.account(edit.Account)
	if err != nil {
		return "", err
	}
	session, release, err := engine.lease(account)
	if err != nil {
		return "", err
	}
	defer release()
	name, err := session.CreateFolder(edit.Name, strings.TrimSpace(edit.To))
	if err != nil {
		return "", err
	}
	return name, engine.st.SaveFolderList(account.ID, append(slices.Clone(account.Folders), store.Folder{Name: name, Local: true}))
}
