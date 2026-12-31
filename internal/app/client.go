package app

import (
	"bytes"
	"cmp"
	"errors"
	"maps"
	"net/mail"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/store"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"
)

// Item is one mail in a list.
type Item struct {
	ID      int64  `json:"id"`
	Account int64  `json:"account"`
	Key     string `json:"key"` // the row that holds this mail
	Group   int    `json:"group"`
	Name    string `json:"name"`
	Addr    string `json:"addr"`
	Real    string `json:"real,omitempty"` // the sender behind Hide My Email
	Subject string `json:"subject"`
	Date    int64  `json:"date"`
	Seen    bool   `json:"seen"`
	Flagged bool   `json:"flagged"`
	Folder  string `json:"folder"` // empty means the inbox
	Unsub   *Unsub `json:"unsub"`
	Warn    string `json:"warn"`          // other folders only
	Mine    bool   `json:"mine"`          // sent by the user
	Hit     string `json:"hit,omitempty"` // a search found it in the "text" or in the "head"
	fake    bool   // spam from a sender that looks fake
	text    text   // for the search
	msg     *classify.Msg
}

type index struct {
	used     map[string]store.Use // the log is slow to count, and only actions change it
	size     map[int64]int64
	rows     []*Row
	accounts []store.Account
	rules    []store.Rule
	items    []*Item // newest first
	byID     map[int64]*Item
	known    *classify.Known
}

type indexCache struct {
	mu  sync.Mutex
	gen int
	ix  *index
}

func (c *indexCache) drop() { c.mu.Lock(); c.gen++; c.ix = nil; c.mu.Unlock() }

// indexed returns the grouped inbox. A change drops the cached copy.
func (a *App) indexed() (*index, error) {
	c := &a.index
	c.mu.Lock()
	ix, gen := c.ix, c.gen
	c.mu.Unlock()
	if ix != nil {
		return ix, nil
	}
	rows, acc, rules, err := a.rows()
	if err != nil {
		return nil, err
	}
	ix = &index{rows: rows, accounts: acc, rules: rules, byID: map[int64]*Item{}}
	var inbox []*classify.Msg
	for _, r := range rows {
		for _, m := range r.msgs {
			id := m.ID
			if r.Group == Spam {
				id = -id // the two tables count separately
			}
			it := &Item{ID: id, Account: m.Account, Key: r.Key, Group: r.Group, Name: m.FromName, Addr: m.FromAddr, Real: m.Hidden(), Subject: m.Subject,
				Date: m.Date, Seen: m.Seen, Flagged: m.Flagged, Folder: m.Folder, Unsub: unsubOf(m, r.Group), msg: m,
				text: textOf(m.FromName, m.FromAddr, m.Hidden(), m.Subject, m.Folder)}
			if r.Group != Spam {
				inbox = append(inbox, m)
			}
			ix.items = append(ix.items, it)
			ix.byID[id] = it
		}
	}
	if ix.used, err = a.st.Used(); err != nil {
		return nil, err
	}
	if ix.size, err = a.st.LogSize(); err != nil {
		return nil, err
	}
	policy, err := a.st.Policy()
	if err != nil {
		return nil, err
	}
	ix.known = classify.NewKnown(inbox, policy, addresses(acc)...)
	for _, it := range ix.items {
		if it.Group == Spam {
			m := *it.msg
			m.SpamFlag = false // the flag alone does not mean fake
			if it.fake = len(ix.known.Suspicious(&m)) > 0; it.fake {
				it.Unsub = nil
			}
		}
	}
	sort.Slice(ix.items, func(i, j int) bool {
		x, y := ix.items[i], ix.items[j]
		return x.Date > y.Date || x.Date == y.Date && x.ID > y.ID
	})
	c.mu.Lock()
	// A running task changes the data, so only a settled result is kept.
	if c.gen == gen && a.op.TryLock() {
		c.ix = ix
		a.op.Unlock()
	}
	c.mu.Unlock()
	return ix, nil
}

// Filter selects mails. Empty fields match everything.
type Filter struct {
	Account         int64
	Group           int
	Key             string
	Folder          string // one folder of the user
	Query           string
	Unread, Starred bool
	Offset, Limit   int
	Near            bool   // similar mails too, if there are few exact ones
	Sort            string // from, subject, or date. Empty puts the best match of a search first
	Asc             bool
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

// fold makes a search ignore case and accents: "ksiazki" finds "KSIĄŻKI".
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		if r == 'ł' {
			return 'l'
		}
		return r
	}, norm.NFD.String(strings.ToLower(s)))
}

// sorted returns the items in the order of the filter. The index is newest first.
func sorted(items []*Item, f Filter) []*Item {
	text := map[string]func(*Item) string{
		"from":    func(it *Item) string { return cmp.Or(it.Name, it.Addr) },
		"subject": func(it *Item) string { return pattern.Clean(it.Subject) },
	}[f.Sort]
	if text == nil && !f.Asc {
		return items
	}
	items = slices.Clone(items)
	if text == nil {
		slices.Reverse(items)
		return items
	}
	c, buf := collate.New(language.Und, collate.IgnoreCase), collate.Buffer{}
	keys := make(map[*Item][]byte, len(items))
	for _, it := range items {
		keys[it] = c.KeyFromString(&buf, text(it))
	}
	slices.SortStableFunc(items, func(a, b *Item) int {
		if n := bytes.Compare(keys[a], keys[b]); f.Asc {
			return n
		} else {
			return -n
		}
	})
	return items
}

func (a *App) List(f Filter) (*Page, error) {
	ix, err := a.indexed()
	if err != nil {
		return nil, err
	}
	w := want(f.Query)
	exact, similar, lit := map[int][]*Item{}, map[int][]*Item{}, map[string]bool{}
	seen := map[*Item]int{}
	items := sorted(ix.items, f)
	total := 0
	for _, it := range items {
		if !f.fits(it) {
			continue
		}
		at := 0
		if len(w.words) > 0 {
			at = w.rank(it.text)
		}
		if at < 0 {
			continue
		}
		seen[it] = at
		total++
		if f.Sort != "" {
			at = 0 // the order of the user wins
		}
		exact[at] = append(exact[at], it)
	}
	if f.Near && f.Offset == 0 && total < nearShow || f.Near && total == 0 {
		for _, it := range items {
			if _, ok := seen[it]; ok || !f.fits(it) || len(w.words) == 0 {
				continue
			}
			if at := w.near(it.text, lit); at >= 0 {
				similar[at] = append(similar[at], it)
			}
		}
	}
	p := &Page{Items: []*Item{}, Keys: map[string]int{}}
	found, more := byRank(exact), byRank(similar)
	if total == 0 && len(more) > 0 {
		p.Near, found, more = true, more, nil
		if f.Sort != "" {
			in := map[*Item]bool{}
			for _, it := range found {
				in[it] = true
			}
			found = slices.DeleteFunc(slices.Clone(items), func(it *Item) bool { return !in[it] })
		}
	}
	p.Total = len(found)
	p.Items = append(p.Items, found[min(f.Offset, len(found)):min(f.Offset+f.Limit, len(found))]...)
	p.Similar = more[:min(len(more), nearShow)]
	p.Lit = slices.Sorted(maps.Keys(lit))
	if len(w.words) > 0 {
		for i, it := range found {
			if p.Keys[it.Key] == 0 {
				p.Keys[it.Key] = i + 1
			}
		}
	}
	return p, nil
}

// reader keeps one connection per account, so mails open fast.
// A session closes itself when it is idle.
type reader struct {
	mu     sync.Mutex
	open   map[int64]*mailbox.Session
	cache  sync.Mutex // for the bodies, so a loaded mail never waits for the server
	bodies map[int64]*mailbox.Body
	order  []int64
}

func (r *reader) close(acct int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s := r.open[acct]; s != nil {
		s.Close()
		delete(r.open, acct)
	}
	r.cache.Lock()
	defer r.cache.Unlock()
	r.bodies, r.order = nil, nil
}

func (r *reader) cached(id int64) *mailbox.Body {
	r.cache.Lock()
	defer r.cache.Unlock()
	return r.bodies[id]
}

// use runs f and connects again once if the old connection is dead.
func (a *App) use(acct int64, f func(*mailbox.Session) error) error {
	return a.useOf(&a.reader, acct, f)
}

func (a *App) useOf(r *reader, acct int64, f func(*mailbox.Session) error) error {
	for {
		s := r.open[acct]
		fresh := s == nil
		if fresh {
			ac, err := a.account(acct)
			if err != nil {
				return err
			}
			if s, err = a.open(ac); err != nil {
				return err
			}
			if r.open == nil {
				r.open = map[int64]*mailbox.Session{}
			}
			r.open[acct] = s
		}
		err := f(s)
		if err == nil || errors.Is(err, mailbox.ErrGone) {
			return err
		}
		s.Close()
		delete(r.open, acct)
		if fresh {
			return err
		}
	}
}

// Read loads one mail. Bodies stay in memory only.
func (a *App) Read(id int64) (*Item, *mailbox.Body, error) {
	ix, err := a.indexed()
	if err != nil {
		return nil, nil, err
	}
	it := a.item(ix, id)
	if it == nil {
		return nil, nil, mailbox.ErrGone
	}
	r := &a.reader
	if b := r.cached(id); b != nil {
		return it, b, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if b := r.cached(id); b != nil {
		return it, b, nil
	}
	var b *mailbox.Body
	if err := a.use(it.Account, func(s *mailbox.Session) (err error) {
		b, err = s.Read(folderOf(it), it.msg.UIDValidity, it.msg.UID)
		return
	}); err != nil {
		return nil, nil, err
	}
	r.cache.Lock()
	defer r.cache.Unlock()
	if len(r.order) >= 8 {
		delete(r.bodies, r.order[0])
		r.order = r.order[1:]
	}
	if r.bodies == nil {
		r.bodies = map[int64]*mailbox.Body{}
	}
	r.bodies[id] = b
	r.order = append(r.order, id)
	return it, b, nil
}

// pick groups the selected mails by account.
func (a *App) pick(ids []int64, want func(*Item) bool) (map[int64][]*Item, error) {
	ix, err := a.indexed()
	if err != nil {
		return nil, err
	}
	out := map[int64][]*Item{}
	for _, id := range ids {
		if it := a.item(ix, id); it != nil && want(it) {
			out[it.Account] = append(out[it.Account], it)
		}
	}
	if len(out) == 0 {
		return nil, mailbox.ErrGone
	}
	return out, nil
}

// SetFlag changes the star or the read state of the selected mails.
func (a *App) SetFlag(ids []int64, seen, on bool) error {
	sel, err := a.pick(ids, func(it *Item) bool { return it.Group != Spam })
	if err != nil {
		return err
	}
	a.reader.mu.Lock()
	defer a.reader.mu.Unlock()
	defer a.index.drop()
	for acct, items := range sel {
		type box struct {
			folder string
			valid  uint32
			live   bool
		}
		byBox := map[box][]*Item{}
		for _, it := range items {
			k := box{folderOf(it), it.msg.UIDValidity, it.ID > liveBase}
			byBox[k] = append(byBox[k], it)
		}
		for k, items := range byBox {
			for c := range slices.Chunk(items, mailbox.Chunk) {
				var uids []uint32
				var done []int64
				for _, it := range c {
					uids, done = append(uids, it.msg.UID), append(done, it.ID)
				}
				if err := a.use(acct, func(s *mailbox.Session) error { return s.SetFlag(k.folder, k.valid, uids, seen, on) }); err != nil {
					return err
				}
				if done[0] > liveBase {
					a.live.flag(done, seen, on)
					continue
				}
				if err := a.st.SetFlag(done, seen, on); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// ArchiveMails moves the selected mails. Suspicious mails stay.
func (a *App) ArchiveMails(ids []int64) (*Result, error) { return a.moveMails(ids, store.ToArchive) }

// DeleteMails moves the selected inbox or spam mails to the trash.
func (a *App) DeleteMails(ids []int64) (*Result, error) { return a.moveMails(ids, store.ToTrash) }

func (a *App) moveMails(ids []int64, to int) (*Result, error) {
	defer a.begin()()
	return a.moveSelected(ids, to)
}

func (a *App) moveSelected(ids []int64, to int) (*Result, error) {
	sel, err := a.pick(ids, func(it *Item) bool { return it.Group < Spam || it.Group == Spam && to == store.ToTrash })
	if err != nil {
		return nil, err
	}
	accounts, err := a.st.Accounts()
	if err != nil {
		return nil, err
	}
	res := &Result{Errors: []string{}}
	for _, ac := range accounts {
		var j job
		senders := map[string]bool{}
		for _, it := range sel[ac.ID] {
			if to != store.ToArchive || it.Group != Suspicious {
				j.msgs = append(j.msgs, it.msg)
				senders[it.Addr] = true
				j.title = it.Addr + ": " + it.Subject
			}
		}
		if len(j.msgs) > 1 {
			j.title = "Selected mails"
			if len(senders) == 1 {
				j.title = sel[ac.ID][0].Addr
			}
		}
		n, err := a.move(ac, []job{j}, false, to)
		res.Skipped -= n
		res.count(to, n)
		if err != nil {
			res.Errors = append(res.Errors, ac.Name+": "+err.Error())
		}
	}
	res.Skipped += len(ids)
	return res, nil
}

// ToInbox moves the selected mails from spam or another folder to the inbox.
func (a *App) ToInbox(ids []int64) (*Result, error) {
	defer a.begin()()
	return a.toInbox(ids)
}

func (a *App) toInbox(ids []int64) (*Result, error) {
	sel, err := a.pick(ids, func(it *Item) bool { return it.Group >= Spam })
	if err != nil {
		return nil, err
	}
	var msgs []*classify.Msg
	for _, items := range sel {
		for _, it := range items {
			msgs = append(msgs, it.msg)
		}
	}
	return a.rescue(msgs)
}

func (a *App) rescue(msgs []*classify.Msg) (*Result, error) {
	accounts, err := a.st.Accounts()
	if err != nil {
		return nil, err
	}
	res := &Result{Errors: []string{}}
	for _, ac := range accounts {
		var ms []*classify.Msg
		for _, m := range msgs {
			if m.Account == ac.ID {
				ms = append(ms, m)
			}
		}
		if len(ms) == 0 {
			continue
		}
		n, err := a.rescueFrom(ac, ms)
		res.Restored += n
		err = errors.Join(err, a.resync(ac))
		if err != nil {
			res.Errors = append(res.Errors, ac.Name+": "+err.Error())
		}
	}
	return res, nil
}

func (a *App) rescueFrom(ac store.Account, ms []*classify.Msg) (int, error) {
	s, release, err := a.lease(ac)
	if err != nil {
		return 0, err
	}
	defer release()
	byFolder := map[string][]*classify.Msg{}
	for _, m := range ms {
		byFolder[m.Folder] = append(byFolder[m.Folder], m)
	}
	n := 0
	for folder, ms := range byFolder {
		box, err := s.Folder(folder, false)
		if err != nil {
			return n, err
		}
		var uids []uint32
		var ids []string
		for _, m := range ms {
			if m.UIDValidity == box.Validity && box.All[m.UID] {
				uids = append(uids, m.UID)
				if m.MessageID != "" {
					ids = append(ids, m.MessageID)
				}
			}
		}
		if err := a.st.Stay(ac.ID, ids); err != nil {
			return n, err
		}
		for c := range slices.Chunk(uids, mailbox.Chunk) {
			if err := s.ToInbox(c, folder); err != nil {
				return n, err
			}
			n += len(c)
		}
	}
	return n, nil
}

// Folders is the folder setup of one account.
type Folders struct {
	ID      int64    `json:"id"`
	All     []string `json:"all"`
	Archive string   `json:"archive"`
	Spam    []string `json:"spam"`
	// RulesOff lists the folders that no archive rule touches.
	RulesOff []string `json:"rulesOff"`
}

func (a *App) Folders(id int64) (*Folders, error) {
	ac, err := a.account(id)
	if err != nil {
		return nil, err
	}
	f := &Folders{ID: id, RulesOff: strings.FieldsFunc(ac.RulesOff, func(r rune) bool { return r == '\n' })}
	a.reader.mu.Lock()
	defer a.reader.mu.Unlock()
	err = a.use(id, func(s *mailbox.Session) (err error) {
		if f.All, err = s.Folders(); err != nil {
			return
		}
		if f.Spam, err = s.SpamFolders(ac.Spam); err != nil {
			return
		}
		f.Archive = ac.Archive
		if f.Archive == "" {
			f.Archive, err = s.FindArchive("")
		}
		return
	})
	if f.Spam == nil {
		f.Spam = []string{}
	}
	return f, err
}

// SetFolders saves which folders are the archive and spam.
func (a *App) SetFolders(f Folders) error {
	defer a.begin()()
	if slices.Contains(f.Spam, f.Archive) || slices.Contains(f.Spam, mailbox.Inbox) || f.Archive == mailbox.Inbox {
		return errors.New("Spam, archive and inbox must be different folders")
	}
	spam := strings.Join(f.Spam, "\n")
	if spam == "" {
		spam = "-"
	}
	return a.st.SetFolders(f.ID, f.Archive, spam, strings.Join(f.RulesOff, "\n"))
}

// AnswersAway returns the addresses for answers that are not in the domain of the sender.
func AnswersAway(it *Item, b *mailbox.Body) []string {
	away := []string{}
	for _, s := range b.ReplyTo {
		if a, err := mail.ParseAddress(s); err == nil && classify.Domain(a.Address) != classify.Domain(it.Addr) {
			away = append(away, a.Address)
		}
	}
	return away
}

// sentKey starts the key of a row with sent mail. That is no person.
var sentKey = strconv.Itoa(People) + "|sent|"

// byRank puts the lists in one list, the lowest number first.
func byRank(lists map[int][]*Item) (out []*Item) {
	for _, at := range slices.Sorted(maps.Keys(lists)) {
		out = append(out, lists[at]...)
	}
	return
}

// fits tells if a mail is in the view. The words of a search do not count here.
func (f Filter) fits(it *Item) bool {
	if it.Group == Spam && f.Group != Spam && f.Key != it.Key {
		return false
	}
	return !(f.Account != 0 && it.Account != f.Account || f.Group != 0 && (it.Group != f.Group || strings.HasPrefix(it.Key, sentKey)) ||
		f.Key != "" && it.Key != f.Key || f.Folder != "" && it.Folder != f.Folder || f.Unread && it.Seen || f.Starred && !it.Flagged)
}
