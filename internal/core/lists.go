package core

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

// Item is one mail in a list.
type Item struct {
	ID      int64         `json:"id"`
	Account int64         `json:"account"`
	Key     string        `json:"key"` // the row that holds this mail
	Group   int           `json:"group"`
	Name    string        `json:"name"`
	Addr    string        `json:"addr"`
	Real    string        `json:"real,omitempty"` // the sender behind Hide My Email
	Subject string        `json:"subject"`
	Date    int64         `json:"date"`
	Seen    bool          `json:"seen"`
	Flagged bool          `json:"flagged"`
	Folder  string        `json:"folder"` // empty means the inbox
	Unsub   *Unsub        `json:"unsub"`
	Warn    string        `json:"warn"`          // other folders only
	Mine    bool          `json:"mine"`          // sent by the user
	Hit     string        `json:"hit,omitempty"` // a search found it in the "text" or in the "head"
	Fake    bool          `json:"-"`             // spam from a sender that looks fake
	Text    Text          `json:"-"`             // for the search
	Msg     *classify.Msg `json:"-"`
}

type Index struct {
	Used     map[string]store.Use // the log is slow to count, and only actions change it
	Size     map[int64]int64
	Rows     []*groups.Row
	Accounts []store.Account
	Rules    []store.Rule
	Items    []*Item // newest first
	byID     map[int64]*Item
	known    *classify.Known
}

type indexCache struct {
	mu  sync.Mutex
	gen int
	ix  *Index
}

func (c *indexCache) Drop() { c.mu.Lock(); c.gen++; c.ix = nil; c.mu.Unlock() }

// Indexed returns the grouped inbox. A change drops the cached copy.
func (c *Core) Indexed() (*Index, error) {
	cache := &c.Lists
	cache.mu.Lock()
	fresh, gen := cache.ix, cache.gen
	cache.mu.Unlock()
	if fresh != nil {
		return fresh, nil
	}
	fresh, err := c.newIndex()
	if err != nil {
		return nil, err
	}
	cache.mu.Lock()
	// A running task changes the data, so only a settled result is kept.
	if cache.gen == gen && c.Working.TryLock() {
		cache.ix = fresh
		c.Working.Unlock()
	}
	cache.mu.Unlock()
	return fresh, nil
}

func (c *Core) newIndex() (*Index, error) {
	rows, accounts, rules, err := c.Rows()
	if err != nil {
		return nil, err
	}
	used, usedErr := c.Store.Used()
	size, sizeErr := c.Store.LogSize()
	policy, policyErr := c.Store.Policy()
	if err := errors.Join(usedErr, sizeErr, policyErr); err != nil {
		return nil, err
	}
	fresh := &Index{Rows: rows, Accounts: accounts, Rules: rules, Used: used, Size: size, byID: map[int64]*Item{}}
	var inbox []*classify.Msg
	for _, row := range rows {
		if row.Group != groups.Spam {
			inbox = append(inbox, row.Msgs...)
		}
		for _, msg := range row.Msgs {
			item := itemOf(row, msg)
			fresh.Items = append(fresh.Items, item)
			fresh.byID[item.ID] = item
		}
	}
	fresh.known = classify.NewKnown(inbox, policy, groups.Addresses(accounts)...)
	fresh.markFakes()
	slices.SortFunc(fresh.Items, func(first, second *Item) int {
		return cmp.Or(cmp.Compare(second.Date, first.Date), cmp.Compare(second.ID, first.ID))
	})
	return fresh, nil
}

func itemOf(row *groups.Row, msg *classify.Msg) *Item {
	id := msg.ID
	if row.Group == groups.Spam {
		id = -id // the two tables count separately
	}
	return &Item{ID: id, Account: msg.Account, Key: row.Key, Group: row.Group, Name: msg.FromName, Addr: msg.FromAddr, Real: msg.Hidden(), Subject: msg.Subject,
		Date: msg.Date, Seen: msg.Seen, Flagged: msg.Flagged, Folder: msg.Folder, Unsub: UnsubOf(msg, row.Group), Msg: msg,
		Text: TextOf(msg.FromName, msg.FromAddr, msg.Hidden(), msg.Subject, msg.Folder)}
}

// markFakes finds spam with a false sender. Such a mail gets no button to unsubscribe.
func (ix *Index) markFakes() {
	for _, item := range ix.Items {
		if item.Group != groups.Spam {
			continue
		}
		msg := *item.Msg
		msg.SpamFlag = false // the flag alone does not mean fake
		if item.Fake = len(ix.known.Suspicious(&msg)) > 0; item.Fake {
			item.Unsub = nil
		}
	}
}

type Page struct {
	Total int     `json:"total"`
	Items []*Item `json:"items"`
	// Keys are the groups with a mail that the search finds. The lowest number is the best match.
	Keys map[string]int `json:"keys,omitempty"`
	// Near tells that there is no exact match, so all items are only similar.
	Near    bool     `json:"near,omitempty"`
	Similar []*Item  `json:"similar,omitempty"`
	Lit     []string `json:"lit,omitempty"` // similar words, to mark them
	// Errors are from accounts that did not answer. The mails of the others are here.
	Errors []string `json:"errors,omitempty"`
}

// Fold makes a search ignore case and accents: "ksiazki" finds "KSIĄŻKI".
func Fold(text string) string {
	return strings.Map(func(char rune) rune {
		if unicode.Is(unicode.Mn, char) {
			return -1
		}
		if char == 'ł' {
			return 'l'
		}
		return char
	}, norm.NFD.String(strings.ToLower(text)))
}

// Pick groups the selected mails by account.
func (c *Core) Pick(ids []int64, want func(*Item) bool) (map[int64][]*Item, error) {
	index, err := c.Indexed()
	if err != nil {
		return nil, err
	}
	out := map[int64][]*Item{}
	for _, id := range ids {
		if item := c.item(index, id); item != nil && want(item) {
			out[item.Account] = append(out[item.Account], item)
		}
	}
	if len(out) == 0 {
		return nil, mailbox.ErrGone
	}
	return out, nil
}

const PageOf = 100 // mails on one page of a folder

// Text is what the search sees of a mail. All of it is folded: no case, no accents.
type Text struct {
	Fields []string // name, address and subject
	All    string
	Words  []string
}

func TextOf(name, addr, real, subject, folder string) Text {
	words := Text{Fields: []string{Fold(name), Fold(addr), Fold(real), Fold(subject)}}
	words.All = strings.Join(append(slices.Clone(words.Fields), Fold(folder)), " ")
	words.Words = strings.FieldsFunc(words.All, func(char rune) bool { return !Letter(char) })
	return words
}

func Letter(char rune) bool { return unicode.IsLetter(char) || unicode.IsDigit(char) }

func (c *Core) item(all *Index, id int64) *Item {
	if id > LiveBase {
		return c.Live.get(id)
	}
	return all.byID[id]
}

func FolderOf(item *Item) string {
	return cmp.Or(item.Msg.Folder, mailbox.Inbox)
}
