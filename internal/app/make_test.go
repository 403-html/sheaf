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
func (a *App) MakeFolder(q FolderEdit) (string, error) {
	defer a.begin()()
	ac, err := a.account(q.Account)
	if err == nil && q.Name != "" {
		_, err = a.checkFolder(q.Account, q.Name)
	}
	if err != nil {
		return "", err
	}
	s, release, err := a.lease(ac)
	if err != nil {
		return "", err
	}
	defer release()
	name, err := s.CreateFolder(q.Name, strings.TrimSpace(q.To))
	if err != nil {
		return "", err
	}
	return name, a.st.SaveFolderList(ac.ID, append(slices.Clone(ac.Folders), store.Folder{Name: name, Local: true}))
}
