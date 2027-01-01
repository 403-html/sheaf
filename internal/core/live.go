package core

import (
	"fmt"
	"strings"
	"sync"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

// live holds the mails of other folders that are on screen.
type live struct {
	mu    sync.Mutex
	next  int64
	ids   map[string]int64
	items map[int64]*Item
}

const LiveBase = 1 << 40 // far above the database IDs

func (l *live) Add(item *Item) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ids == nil || len(l.ids) > 20000 {
		l.ids, l.items = map[string]int64{}, map[int64]*Item{}
	}
	key := fmt.Sprintf("%d\n%s\n%d\n%d", item.Account, item.Msg.Folder, item.Msg.UIDValidity, item.Msg.UID)
	if l.ids[key] == 0 {
		l.next++
		l.ids[key] = LiveBase + l.next
	}
	item.ID = l.ids[key]
	l.items[item.ID] = item
}

func (l *live) get(id int64) *Item { l.mu.Lock(); defer l.mu.Unlock(); return l.items[id] }

// Forget drops the mails of a removed account.
func (l *live) Forget(acct int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key, id := range l.ids {
		if item := l.items[id]; item != nil && item.Account == acct {
			delete(l.items, id)
			delete(l.ids, key)
		}
	}
}

func (l *live) Flag(ids []int64, seen, isOn bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, id := range ids {
		if old := l.items[id]; old != nil {
			item := *old // others may read the old value
			if seen {
				item.Seen = isOn
			} else {
				item.Flagged = isOn
			}
			l.items[id] = &item
		}
	}
}

func (c *Core) LiveItem(all *Index, account store.Account, role string, msg *classify.Msg) *Item {
	msg.Kind, msg.Account = account.Kind, account.ID
	item := &Item{Account: account.ID, Group: groups.Other, Name: msg.FromName, Addr: msg.FromAddr, Real: msg.Hidden(), Subject: msg.Subject, Date: msg.Date, Seen: msg.Seen, Flagged: msg.Flagged, Mine: role == mailbox.RoleSent, Msg: msg}
	if role == mailbox.RoleSent || role == mailbox.RoleDrafts {
		item.Name = msg.To
	} else {
		item.Warn = strings.Join(all.known.Suspicious(msg), ". ")
		if role == mailbox.RoleSpam && item.Warn == "" {
			item.Warn = "This mail is in a spam folder"
		}
		if item.Warn == "" {
			item.Unsub = UnsubOf(msg, groups.Other)
		}
	}
	c.Live.Add(item)
	return item
}

func RoleFolder(account store.Account, role string) string {
	for _, folder := range account.Folders {
		if folder.Role == role {
			return folder.Name
		}
	}
	return ""
}
