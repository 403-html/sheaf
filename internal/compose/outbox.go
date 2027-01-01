package compose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

const (
	demoWait    = 3 * time.Second // the demo does not wait so long
	flushTime   = 20 * time.Second
	wrotePref   = "wrote"
	maxWrote    = 300
	maxContacts = 1000
)

// sendWait is the time in which the user can still stop a mail.
const sendWait = 10 * time.Second

// waiting is a mail that goes out when its time is over.
type waiting struct {
	draft     int64
	now, stop chan struct{}
	done      chan struct{}
	watched   bool // a page waits for the result
	finished  bool // the result is there
	kept      bool // the text is safe, so it must not be saved two times
	res       *Sent
	err       error
	keep      func()       // saves the text on the server or on this computer
	store     func() error // saves it on this computer, without a server
}

type outbox struct {
	mu   sync.Mutex
	next int64
	all  map[int64]*waiting // until a page reads the result
}

// Queued tells the page how long the user can still stop the mail.
type Queued struct {
	ID int64 `json:"id"`
	MS int64 `json:"ms"`
}

// Queue checks the mail now and sends it later. It also goes out if the page is closed.
func (c *Composer) Queue(draft Draft) (*Queued, error) {
	box := &c.out
	box.mu.Lock()
	for _, waiting := range box.all {
		if draft.Draft != 0 && waiting.draft == draft.Draft {
			box.mu.Unlock()
			return nil, errors.New("This mail is already on its way")
		}
	}
	box.next++
	id, entry := box.next, &waiting{draft: draft.Draft, now: make(chan struct{}), stop: make(chan struct{}), done: make(chan struct{})}
	if box.all == nil {
		box.all = map[int64]*waiting{}
	}
	box.all[id] = entry
	box.mu.Unlock()
	account, mail, old, err := c.compose(draft, false)
	if err == nil {
		_, err = mail.Build(false)
	}
	if err != nil {
		box.forget(id)
		return nil, err
	}
	same := *mail // the sending changes its own one
	box.mu.Lock()
	entry.keep = func() { c.keep(draft, mail) }
	entry.store = func() error { return c.store(draft.Account, &same) }
	box.mu.Unlock()
	wait := c.Wait
	go func() {
		defer close(entry.done)
		select {
		case <-entry.stop:
			box.forget(id)
			return
		case <-entry.now:
		case <-time.After(wait):
			if !box.start(entry) {
				box.forget(id)
				return
			}
		}
		res, err := c.deliver(account, mail, old)
		box.finish(id, entry, res, err)
	}()
	return &Queued{id, wait.Milliseconds()}, nil
}

// finish saves the result. If no page waits for it, a mail that did not go out is kept.
func (o *outbox) finish(id int64, entry *waiting, res *Sent, err error) {
	o.mu.Lock()
	entry.res, entry.err, entry.finished = res, err, true
	isAlone := !entry.watched
	o.mu.Unlock()
	if isAlone {
		o.end(id, entry)
	}
}

// leave is for a page that closed before it got the result. The last one of leave and finish keeps the mail.
func (o *outbox) leave(id int64, entry *waiting) {
	o.mu.Lock()
	entry.watched = false
	isOver := entry.finished
	o.mu.Unlock()
	if isOver {
		o.end(id, entry)
	}
}

// end removes the mail from the list. One that did not go out is kept, but only one time.
func (o *outbox) end(id int64, entry *waiting) {
	o.mu.Lock()
	delete(o.all, id)
	isLost := entry.err != nil && !entry.kept
	entry.kept = entry.kept || isLost
	o.mu.Unlock()
	if isLost {
		entry.keep()
	}
}

// keep saves a mail that did not go out and that no page waits for, so its text is not lost.
func (c *Composer) keep(draft Draft, mail *mailbox.Mail) {
	_, err := c.SaveDraft(draft)
	if err == nil {
		return
	}
	if storeErr := c.store(draft.Account, mail); storeErr != nil { //nomutant:conditionals-negation it only writes a line in the log
		log.Print("outbox: ", errors.Join(err, storeErr))
	}
}

// store writes the mail on this computer. The next good check puts it in the drafts folder.
func (c *Composer) store(account int64, mail *mailbox.Mail) error {
	raw, err := mail.Build(true)
	if err != nil {
		return err
	}
	return c.Store.AddUnsaved(account, raw)
}

// SaveKept moves the kept mails to the drafts folder, now that the server answers.
func (c *Composer) SaveKept(account store.Account) error {
	kept, err := c.Store.Unsaved(account.ID)
	if err != nil || len(kept) == 0 {
		return err
	}
	folder := core.RoleFolder(account, mailbox.RoleDrafts)
	if folder == "" {
		return errors.New("This account has no drafts folder")
	}
	session, release, err := c.Lease(account)
	if err != nil {
		return err
	}
	defer release()
	for _, mail := range kept {
		if _, _, err := session.Save(folder, mail.Raw, true); err != nil {
			return fmt.Errorf("Draft not saved: %w", err)
		}
		if err := c.Store.DropUnsaved(mail.ID); err != nil {
			return err
		}
	}
	return nil
}

func (o *outbox) forget(id int64) { o.mu.Lock(); defer o.mu.Unlock(); delete(o.all, id) }

// start closes "now". It is false if the user was faster.
func (o *outbox) start(entry *waiting) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	select {
	case <-entry.stop:
		return false
	case <-entry.now:
	default:
		close(entry.now)
	}
	return true
}

// StopSend is false if the mail is already on its way.
func (c *Composer) StopSend(id int64) bool {
	box := &c.out
	box.mu.Lock()
	defer box.mu.Unlock()
	waiting := box.all[id]
	if waiting == nil {
		return false
	}
	select {
	case <-waiting.now:
		return false
	case <-waiting.stop:
	default:
		close(waiting.stop)
	}
	return true
}

// WaitSend returns the result of the sending.
func (c *Composer) WaitSend(ctx context.Context, id int64) (*Sent, error) {
	box := &c.out
	box.mu.Lock()
	waiting := box.all[id]
	if waiting != nil {
		waiting.watched = true
	}
	box.mu.Unlock()
	if waiting == nil {
		return &Sent{}, nil
	}
	select {
	case <-waiting.done:
		if ctx.Err() != nil { // the page closed at the same moment
			box.leave(id, waiting)
			return nil, ctx.Err()
		}
		box.forget(id)
		if waiting.res == nil && waiting.err == nil {
			return &Sent{}, nil // stopped
		}
		return waiting.res, waiting.err
	case <-ctx.Done():
		box.leave(id, waiting)
		return nil, ctx.Err()
	}
}

// Flush sends the waiting mails at once. Call it before the program ends.
// If a server hangs, the mail stays on this computer. At worst, a sent mail is also in the drafts.
func (c *Composer) Flush() {
	box := &c.out
	late, stop := context.WithTimeout(context.Background(), c.MaxFlush)
	defer stop()
	box.mu.Lock()
	var all []*waiting
	for _, waiting := range box.all {
		all = append(all, waiting)
	}
	box.mu.Unlock()
	for _, waiting := range all {
		box.start(waiting)
	}
	for _, waiting := range all {
		select {
		case <-waiting.done:
		case <-late.Done():
			if err := box.save(waiting); err != nil { //nomutant:conditionals-negation it only writes a line in the log
				log.Print("outbox: ", err)
			}
		}
	}
}

// save puts a mail without a result on this computer.
func (o *outbox) save(entry *waiting) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if entry.finished || entry.kept || entry.store == nil {
		return nil
	}
	entry.kept = true
	return entry.store()
}

// Contact is a suggestion for the "To" field.
type Contact struct {
	Name string `json:"name"`
	Addr string `json:"addr"`
}

// wrote is the list of people that the user sent mail to, newest first.
func (c *Composer) wrote() (contacts []Contact) {
	if prefs, err := c.Store.Prefs(); err == nil {
		_ = json.Unmarshal([]byte(prefs[wrotePref]), &contacts) // a broken list only means fewer suggestions
	}
	return
}

func (c *Composer) remember(contacts []Contact) {
	c.out.mu.Lock()
	defer c.out.mu.Unlock()
	contacts = unique(append(contacts, c.wrote()...))
	if data, err := json.Marshal(contacts[:min(len(contacts), maxWrote)]); err == nil {
		_ = c.Store.SetPref(wrotePref, string(data)) // the mail is out, and only a suggestion is missing
	}
}

// unique keeps the first of each address, but takes a name from a later one if it has none.
func unique(contacts []Contact) (out []Contact) {
	places := map[string]int{}
	for _, contact := range contacts {
		key := core.Fold(contact.Addr)
		if i, ok := places[key]; !ok {
			places[key] = len(out)
			out = append(out, contact)
		} else if out[i].Name == "" {
			out[i].Name = contact.Name
		}
	}
	return
}

// noAnswer is an address that nobody reads.
var noAnswer = regexp.MustCompile(`(?i)(no|not)[-_.]?(reply|answer|odpowiadaj)|nie[-_.]?odpowiadaj|bounce|mailer-daemon`)

// Contacts lists people the user wrote to, then senders that are people. Robots and spam stay out.
func (c *Composer) Contacts() ([]Contact, error) {
	index, err := c.Indexed()
	if err != nil {
		return nil, err
	}
	contacts := c.wrote()
	for _, group := range [][]int{{groups.People}, {groups.Single, groups.Protected}} {
		for _, item := range index.Items {
			if slices.Contains(group, item.Group) && !item.Mine && item.Warn == "" && item.Addr != "" && !noAnswer.MatchString(item.Addr) && (group[0] == groups.People || !classify.Service(item.Addr)) {
				contacts = append(contacts, Contact{item.Name, item.Addr})
			}
		}
	}
	contacts = unique(contacts)
	return append([]Contact{}, contacts[:min(len(contacts), maxContacts)]...), nil
}
