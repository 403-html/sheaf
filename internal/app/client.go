package app

import (
	"bytes"
	"cmp"
	"errors"
	"maps"
	"net/mail"
	"slices"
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

const (
	keptBodies = 8 // opened mails that stay in memory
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
	cache := &a.index
	cache.mu.Lock()
	fresh, gen := cache.ix, cache.gen
	cache.mu.Unlock()
	if fresh != nil {
		return fresh, nil
	}
	fresh, err := a.newIndex()
	if err != nil {
		return nil, err
	}
	cache.mu.Lock()
	// A running task changes the data, so only a settled result is kept.
	if cache.gen == gen && a.op.TryLock() {
		cache.ix = fresh
		a.op.Unlock()
	}
	cache.mu.Unlock()
	return fresh, nil
}

func (a *App) newIndex() (*index, error) {
	rows, accounts, rules, err := a.rows()
	if err != nil {
		return nil, err
	}
	used, usedErr := a.st.Used()
	size, sizeErr := a.st.LogSize()
	policy, policyErr := a.st.Policy()
	if err := errors.Join(usedErr, sizeErr, policyErr); err != nil {
		return nil, err
	}
	fresh := &index{rows: rows, accounts: accounts, rules: rules, used: used, size: size, byID: map[int64]*Item{}}
	var inbox []*classify.Msg
	for _, row := range rows {
		if row.Group != Spam {
			inbox = append(inbox, row.msgs...)
		}
		for _, msg := range row.msgs {
			item := itemOf(row, msg)
			fresh.items = append(fresh.items, item)
			fresh.byID[item.ID] = item
		}
	}
	fresh.known = classify.NewKnown(inbox, policy, addresses(accounts)...)
	fresh.markFakes()
	slices.SortFunc(fresh.items, func(first, second *Item) int {
		return cmp.Or(cmp.Compare(second.Date, first.Date), cmp.Compare(second.ID, first.ID))
	})
	return fresh, nil
}

func itemOf(row *Row, msg *classify.Msg) *Item {
	id := msg.ID
	if row.Group == Spam {
		id = -id // the two tables count separately
	}
	return &Item{ID: id, Account: msg.Account, Key: row.Key, Group: row.Group, Name: msg.FromName, Addr: msg.FromAddr, Real: msg.Hidden(), Subject: msg.Subject,
		Date: msg.Date, Seen: msg.Seen, Flagged: msg.Flagged, Folder: msg.Folder, Unsub: unsubOf(msg, row.Group), msg: msg,
		text: textOf(msg.FromName, msg.FromAddr, msg.Hidden(), msg.Subject, msg.Folder)}
}

// markFakes finds spam with a false sender. Such a mail gets no button to unsubscribe.
func (ix *index) markFakes() {
	for _, item := range ix.items {
		if item.Group != Spam {
			continue
		}
		msg := *item.msg
		msg.SpamFlag = false // the flag alone does not mean fake
		if item.fake = len(ix.known.Suspicious(&msg)) > 0; item.fake {
			item.Unsub = nil
		}
	}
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
func fold(text string) string {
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

// sorted returns the items in the order of the filter. The index is newest first.
func sorted(items []*Item, filter Filter) []*Item {
	text := map[string]func(*Item) string{
		"from":    func(item *Item) string { return cmp.Or(item.Name, item.Addr) },
		"subject": func(item *Item) string { return pattern.Clean(item.Subject) },
	}[filter.Sort]
	if text == nil && !filter.Asc {
		return items
	}
	items = slices.Clone(items)
	if text == nil {
		slices.Reverse(items)
		return items
	}
	collator, buf := collate.New(language.Und, collate.IgnoreCase), collate.Buffer{}
	keys := make(map[*Item][]byte, len(items))
	for _, item := range items {
		keys[item] = collator.KeyFromString(&buf, text(item))
	}
	slices.SortStableFunc(items, func(item, next *Item) int {
		if filter.Asc {
			return bytes.Compare(keys[item], keys[next])
		}
		return bytes.Compare(keys[next], keys[item])
	})
	return items
}

func (a *App) List(filter Filter) (*Page, error) {
	index, err := a.indexed()
	if err != nil {
		return nil, err
	}
	wanted := want(filter.Query)
	items := slices.DeleteFunc(slices.Clone(sorted(index.items, filter)), func(item *Item) bool { return !filter.fits(item) })
	found, others := exactHits(items, wanted, filter.Sort != "")
	page := &Page{Items: []*Item{}, Keys: map[string]int{}}
	var more []*Item
	if filter.Near && len(wanted.words) > 0 && (len(found) == 0 || filter.Offset == 0 && len(found) < nearShow) {
		more, page.Lit = nearHits(others, wanted)
	}
	if len(found) == 0 && len(more) > 0 {
		page.Near, found, more = true, more, nil
		if filter.Sort != "" {
			found = inOrderOf(items, found)
		}
	}
	page.Total = len(found)
	page.Items = append(page.Items, found[min(filter.Offset, len(found)):min(filter.Offset+filter.Limit, len(found))]...)
	page.Similar = more[:min(len(more), nearShow)]
	if len(wanted.words) > 0 {
		for i, item := range found {
			if page.Keys[item.Key] == 0 {
				page.Keys[item.Key] = i + 1
			}
		}
	}
	return page, nil
}

// exactHits are the mails with all words, the best first, and the mails without them.
func exactHits(items []*Item, wanted *wanted, keepOrder bool) (found, others []*Item) {
	byScore := map[int][]*Item{}
	for _, item := range items {
		score := 0
		if len(wanted.words) > 0 {
			score = wanted.rank(item.text)
		}
		if score < 0 {
			others = append(others, item)
			continue
		}
		if keepOrder {
			score = 0 // the order of the user wins
		}
		byScore[score] = append(byScore[score], item)
	}
	return byRank(byScore), others
}

// nearHits are mails with similar words, and these words.
func nearHits(items []*Item, wanted *wanted) (found []*Item, words []string) {
	byScore, lit := map[int][]*Item{}, map[string]bool{}
	for _, item := range items {
		if score := wanted.near(item.text, lit); score >= 0 {
			byScore[score] = append(byScore[score], item)
		}
	}
	return byRank(byScore), slices.Sorted(maps.Keys(lit))
}

func inOrderOf(items, some []*Item) []*Item {
	isIn := map[*Item]bool{}
	for _, item := range some {
		isIn[item] = true
	}
	return slices.DeleteFunc(slices.Clone(items), func(item *Item) bool { return !isIn[item] })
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
	if session := r.open[acct]; session != nil {
		session.Close()
		delete(r.open, acct)
	}
	r.cache.Lock()
	defer r.cache.Unlock()
	r.bodies, r.order = nil, nil
}

func (r *reader) closeAll() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, session := range r.open {
		session.Close()
		delete(r.open, id)
	}
}

func (r *reader) cached(id int64) *mailbox.Body {
	r.cache.Lock()
	defer r.cache.Unlock()
	return r.bodies[id]
}

// use runs f and connects again once if the old connection is dead.
func (a *App) use(acct int64, work func(*mailbox.Session) error) error {
	return a.useOf(&a.reader, acct, work)
}

func (a *App) useOf(source *reader, acct int64, work func(*mailbox.Session) error) error {
	for {
		session := source.open[acct]
		fresh := session == nil
		if fresh {
			account, err := a.account(acct)
			if err != nil {
				return err
			}
			if session, err = a.open(account); err != nil {
				return err
			}
			if source.open == nil {
				source.open = map[int64]*mailbox.Session{}
			}
			source.open[acct] = session
		}
		err := work(session)
		if err == nil || errors.Is(err, mailbox.ErrGone) {
			return err
		}
		session.Close()
		delete(source.open, acct)
		if fresh {
			return err
		}
	}
}

// Read loads one mail. Bodies stay in memory only.
func (a *App) Read(id int64) (*Item, *mailbox.Body, error) {
	index, err := a.indexed()
	if err != nil {
		return nil, nil, err
	}
	item := a.item(index, id)
	if item == nil {
		return nil, nil, mailbox.ErrGone
	}
	reader := &a.reader
	if body := reader.cached(id); body != nil {
		return item, body, nil
	}
	reader.mu.Lock()
	defer reader.mu.Unlock()
	if body := reader.cached(id); body != nil {
		return item, body, nil
	}
	var loaded *mailbox.Body
	if err := a.use(item.Account, func(session *mailbox.Session) (err error) {
		loaded, err = session.Read(folderOf(item), item.msg.UIDValidity, item.msg.UID)
		return
	}); err != nil {
		return nil, nil, err
	}
	reader.cache.Lock()
	defer reader.cache.Unlock()
	if len(reader.order) >= keptBodies {
		delete(reader.bodies, reader.order[0])
		reader.order = reader.order[1:]
	}
	if reader.bodies == nil {
		reader.bodies = map[int64]*mailbox.Body{}
	}
	reader.bodies[id] = loaded
	reader.order = append(reader.order, id)
	return item, loaded, nil
}

// pick groups the selected mails by account.
func (a *App) pick(ids []int64, want func(*Item) bool) (map[int64][]*Item, error) {
	index, err := a.indexed()
	if err != nil {
		return nil, err
	}
	out := map[int64][]*Item{}
	for _, id := range ids {
		if item := a.item(index, id); item != nil && want(item) {
			out[item.Account] = append(out[item.Account], item)
		}
	}
	if len(out) == 0 {
		return nil, mailbox.ErrGone
	}
	return out, nil
}

// SetFlag changes the star or the read state of the selected mails.
func (a *App) SetFlag(ids []int64, seen, isOn bool) error {
	sel, err := a.pick(ids, func(item *Item) bool { return item.Group != Spam })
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
		for _, item := range items {
			place := box{folderOf(item), item.msg.UIDValidity, item.ID > liveBase}
			byBox[place] = append(byBox[place], item)
		}
		for box, items := range byBox {
			for group := range slices.Chunk(items, mailbox.Chunk) {
				var uids []uint32
				var done []int64
				for _, item := range group {
					uids, done = append(uids, item.msg.UID), append(done, item.ID)
				}
				if err := a.use(acct, func(session *mailbox.Session) error { return session.SetFlag(box.folder, box.valid, uids, seen, isOn) }); err != nil {
					return err
				}
				if done[0] > liveBase {
					a.live.flag(done, seen, isOn)
					continue
				}
				if err := a.st.SetFlag(done, seen, isOn); err != nil {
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
	sel, err := a.pick(ids, func(item *Item) bool { return item.Group < Spam || item.Group == Spam && to == store.ToTrash })
	if err != nil {
		return nil, err
	}
	accounts, err := a.st.Accounts()
	if err != nil {
		return nil, err
	}
	res := &Result{Errors: []string{}}
	for _, account := range accounts {
		var picked job
		senders := map[string]bool{}
		for _, item := range sel[account.ID] {
			if to != store.ToArchive || item.Group != Suspicious {
				picked.msgs = append(picked.msgs, item.msg)
				senders[item.Addr] = true
				picked.title = item.Addr + ": " + item.Subject
			}
		}
		if len(picked.msgs) > 1 {
			picked.title = "Selected mails"
			if len(senders) == 1 {
				picked.title = sel[account.ID][0].Addr
			}
		}
		moved, err := a.move(account, []job{picked}, false, to)
		res.Skipped -= moved
		res.count(to, moved)
		if err != nil {
			res.Errors = append(res.Errors, account.Name+": "+err.Error())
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
	sel, err := a.pick(ids, func(item *Item) bool { return item.Group >= Spam })
	if err != nil {
		return nil, err
	}
	var msgs []*classify.Msg
	for _, items := range sel {
		for _, item := range items {
			msgs = append(msgs, item.msg)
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
	for _, account := range accounts {
		var found []*classify.Msg
		for _, msg := range msgs {
			if msg.Account == account.ID {
				found = append(found, msg)
			}
		}
		if len(found) == 0 {
			continue
		}
		moved, err := a.rescueFrom(account, found)
		res.Restored += moved
		err = errors.Join(err, a.resync(account))
		if err != nil {
			res.Errors = append(res.Errors, account.Name+": "+err.Error())
		}
	}
	return res, nil
}

func (a *App) rescueFrom(account store.Account, msgs []*classify.Msg) (int, error) {
	session, release, err := a.lease(account)
	if err != nil {
		return 0, err
	}
	defer release()
	byFolder := map[string][]*classify.Msg{}
	for _, msg := range msgs {
		byFolder[msg.Folder] = append(byFolder[msg.Folder], msg)
	}
	moved := 0
	for folder, again := range byFolder {
		box, err := session.Folder(folder, false)
		if err != nil {
			return moved, err
		}
		var uids []uint32
		var ids []string
		for _, msg := range again {
			if msg.UIDValidity == box.Validity && box.All[msg.UID] {
				uids = append(uids, msg.UID)
				if msg.MessageID != "" {
					ids = append(ids, msg.MessageID)
				}
			}
		}
		if err := a.st.Stay(account.ID, ids); err != nil {
			return moved, err
		}
		for chunk := range slices.Chunk(uids, mailbox.Chunk) {
			if err := session.ToInbox(chunk, folder); err != nil {
				return moved, err
			}
			moved += len(chunk)
		}
	}
	return moved, nil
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
	account, err := a.account(id)
	if err != nil {
		return nil, err
	}
	folders := &Folders{ID: id, RulesOff: strings.FieldsFunc(account.RulesOff, func(char rune) bool { return char == '\n' })}
	a.reader.mu.Lock()
	defer a.reader.mu.Unlock()
	err = a.use(id, func(session *mailbox.Session) (err error) {
		if folders.All, err = session.Folders(); err != nil {
			return
		}
		if folders.Spam, err = session.SpamFolders(account.Spam); err != nil {
			return
		}
		folders.Archive = account.Archive
		if folders.Archive == "" {
			folders.Archive, err = session.FindArchive("")
		}
		return
	})
	if folders.Spam == nil {
		folders.Spam = []string{}
	}
	return folders, err
}

// SetFolders saves which folders are the archive and spam.
func (a *App) SetFolders(folders Folders) error {
	defer a.begin()()
	if slices.Contains(folders.Spam, folders.Archive) || slices.Contains(folders.Spam, mailbox.Inbox) || folders.Archive == mailbox.Inbox {
		return errors.New("Spam, archive and inbox must be different folders")
	}
	spam := strings.Join(folders.Spam, "\n")
	if spam == "" {
		spam = "-"
	}
	return a.st.SetFolders(folders.ID, folders.Archive, spam, strings.Join(folders.RulesOff, "\n"))
}

// AnswersAway returns the addresses for answers that are not in the domain of the sender.
func AnswersAway(item *Item, body *mailbox.Body) []string {
	away := []string{}
	for _, address := range body.ReplyTo {
		if sender, err := mail.ParseAddress(address); err == nil && classify.Domain(sender.Address) != classify.Domain(item.Addr) {
			away = append(away, sender.Address)
		}
	}
	return away
}

// sentKey starts the key of a row with sent mail. That is no person.
var sentKey = strconv.Itoa(People) + "|sent|"

// byRank puts the lists in one list, the lowest number first.
func byRank(lists map[int][]*Item) (out []*Item) {
	for _, score := range slices.Sorted(maps.Keys(lists)) {
		out = append(out, lists[score]...)
	}
	return
}

// fits tells if a mail is in the view. The words of a search do not count here.
func (f Filter) fits(item *Item) bool {
	if item.Group == Spam && f.Group != Spam && f.Key != item.Key || f.Group != 0 && (item.Group != f.Group || strings.HasPrefix(item.Key, sentKey)) {
		return false
	}
	isSame := func(wanted, value string) bool { return wanted == "" || wanted == value }
	return (f.Account == 0 || item.Account == f.Account) && isSame(f.Key, item.Key) && isSame(f.Folder, item.Folder) &&
		!(f.Unread && item.Seen) && !(f.Starred && !item.Flagged)
}
