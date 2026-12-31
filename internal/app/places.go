package app

import (
	"errors"
	"slices"

	"github.com/403-html/sheaf/internal/store"
)

const pageOf = 100 // mails on one page of a folder

// Place reads one page of the same folder of all accounts, for example Sent. "from" says
// how many mails of each account the page already has. Account 0 means all.
func (a *App) Place(role string, acct int64, query string, from map[int64]int) (*Page, error) {
	if !slices.Contains([]string{"sent", "drafts", "archive", "trash"}, role) {
		return nil, errFolder
	}
	accounts, err := a.st.Accounts()
	if err != nil {
		return nil, err
	}
	out, fails := &Page{}, []error{}
	var lists [][]*Item
	for _, ac := range accounts {
		name := roleFolder(ac, role)
		if acct != 0 && ac.ID != acct || name == "" {
			continue
		}
		p, err := a.Folder(ac.ID, name, query, max(from[ac.ID], 0))
		if err != nil {
			fails = append(fails, named(ac, err))
			continue
		}
		out.Total += p.Total
		lists = append(lists, p.Items)
	}
	if len(lists) == 0 && len(fails) > 0 {
		return nil, errors.Join(fails...)
	}
	for _, err := range fails {
		out.Errors = append(out.Errors, err.Error())
	}
	out.Items = newestFirst(lists, pageOf)
	return out, nil
}

func named(ac store.Account, err error) error { return errors.New(ac.Name + ": " + err.Error()) }

// newestFirst takes the newest first mail of all lists, again and again. The order inside
// a list stays, so the next page starts where this one ends.
func newestFirst(lists [][]*Item, limit int) []*Item {
	out := []*Item{}
	for len(out) < limit {
		best := -1
		for i, l := range lists {
			if len(l) > 0 && (best < 0 || l[0].Date > lists[best][0].Date) {
				best = i
			}
		}
		if best < 0 {
			break
		}
		out, lists[best] = append(out, lists[best][0]), lists[best][1:]
	}
	return out
}
