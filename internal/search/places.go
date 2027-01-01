package search

import (
	"errors"
	"slices"

	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

// Place reads one page of the same folder of all accounts, for example Sent. "from" says
// how many mails of each account the page already has. Account 0 means all.
func (f *Finder) Place(role string, acct int64, query string, from map[int64]int) (*core.Page, error) {
	if !slices.Contains([]string{mailbox.RoleSent, mailbox.RoleDrafts, mailbox.RoleArchive, mailbox.RoleTrash}, role) {
		return nil, core.ErrFolder
	}
	accounts, err := f.Store.Accounts()
	if err != nil {
		return nil, err
	}
	out, fails := &core.Page{}, []error{}
	var lists [][]*core.Item
	for _, account := range accounts {
		name := core.RoleFolder(account, role)
		if acct != 0 && account.ID != acct || name == "" {
			continue
		}
		found, err := f.Folder(account.ID, name, query, max(from[account.ID], 0))
		if err != nil {
			fails = append(fails, named(account, err))
			continue
		}
		out.Total += found.Total
		lists = append(lists, found.Items)
	}
	if len(lists) == 0 && len(fails) > 0 {
		return nil, errors.Join(fails...)
	}
	for _, err := range fails {
		out.Errors = append(out.Errors, err.Error())
	}
	out.Items = newestFirst(lists, core.PageOf)
	return out, nil
}

func named(account store.Account, err error) error {
	return errors.New(account.Name + ": " + err.Error())
}

// newestFirst takes the newest first mail of all lists, again and again. The order inside
// a list stays, so the next page starts where this one ends.
func newestFirst(lists [][]*core.Item, limit int) []*core.Item {
	out := []*core.Item{}
	for len(out) < limit {
		best := -1
		for i, items := range lists {
			if len(items) > 0 && (best < 0 || items[0].Date > lists[best][0].Date) {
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
