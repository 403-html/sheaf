package app

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/403-html/sheaf/internal/classify"
)

// ---- outbox ----

// sendWait is the time in which the user can still stop a mail.
const sendWait = 10 * time.Second

// waiting is a mail that goes out when its time is over.
type waiting struct {
	draft     int64
	now, stop chan struct{}
	done      chan struct{}
	watched   bool // a page waits for the result
	res       *Sent
	err       error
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
func (a *App) Queue(d Draft) (*Queued, error) {
	o := &a.out
	o.mu.Lock()
	for _, w := range o.all {
		if d.Draft != 0 && w.draft == d.Draft {
			o.mu.Unlock()
			return nil, errors.New("This mail is already on its way")
		}
	}
	o.next++
	id, w := o.next, &waiting{draft: d.Draft, now: make(chan struct{}), stop: make(chan struct{}), done: make(chan struct{})}
	if o.all == nil {
		o.all = map[int64]*waiting{}
	}
	o.all[id] = w
	o.mu.Unlock()
	ac, m, old, err := a.compose(d, false)
	if err == nil {
		_, err = m.Build(false)
	}
	if err != nil {
		o.forget(id)
		return nil, err
	}
	wait := sendWait
	if a.insecure {
		wait = 3 * time.Second
	}
	go func() {
		defer close(w.done)
		select {
		case <-w.stop:
			o.forget(id)
			return
		case <-w.now:
		case <-time.After(wait):
			if !o.start(w) {
				o.forget(id)
				return
			}
		}
		w.res, w.err = a.deliver(ac, m, old)
		o.mu.Lock()
		watched := w.watched
		o.mu.Unlock()
		if !watched {
			o.forget(id)
			if w.err != nil {
				a.SaveDraft(d) // nobody sees the error, so the text must not be lost
			}
		}
	}()
	return &Queued{id, wait.Milliseconds()}, nil
}

func (o *outbox) forget(id int64) { o.mu.Lock(); defer o.mu.Unlock(); delete(o.all, id) }

// start closes "now". It is false if the user was faster.
func (o *outbox) start(w *waiting) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	select {
	case <-w.stop:
		return false
	case <-w.now:
	default:
		close(w.now)
	}
	return true
}

// StopSend is false if the mail is already on its way.
func (a *App) StopSend(id int64) bool {
	o := &a.out
	o.mu.Lock()
	defer o.mu.Unlock()
	w := o.all[id]
	if w == nil {
		return false
	}
	select {
	case <-w.now:
		return false
	case <-w.stop:
	default:
		close(w.stop)
	}
	return true
}

// WaitSend returns the result of the sending.
func (a *App) WaitSend(ctx context.Context, id int64) (*Sent, error) {
	o := &a.out
	o.mu.Lock()
	w := o.all[id]
	if w != nil {
		w.watched = true
	}
	o.mu.Unlock()
	if w == nil {
		return &Sent{}, nil
	}
	select {
	case <-w.done:
		o.forget(id)
		if w.res == nil && w.err == nil {
			return &Sent{}, nil // stopped
		}
		return w.res, w.err
	case <-ctx.Done():
		o.mu.Lock()
		w.watched = false
		o.mu.Unlock()
		return nil, ctx.Err()
	}
}

// Flush sends the waiting mails at once. Call it before the program ends.
func (a *App) Flush() {
	o, end := &a.out, time.After(20*time.Second)
	o.mu.Lock()
	var all []*waiting
	for _, w := range o.all {
		all = append(all, w)
	}
	o.mu.Unlock()
	for _, w := range all {
		o.start(w)
	}
	for _, w := range all {
		select {
		case <-w.done:
		case <-end:
			return
		}
	}
}

// ---- addresses ----

// Contact is a suggestion for the "To" field.
type Contact struct {
	Name string `json:"name"`
	Addr string `json:"addr"`
}

const (
	wrotePref   = "wrote"
	maxWrote    = 300
	maxContacts = 1000
)

// wrote is the list of people that the user sent mail to, newest first.
func (a *App) wrote() (l []Contact) {
	if p, err := a.st.Prefs(); err == nil {
		json.Unmarshal([]byte(p[wrotePref]), &l)
	}
	return
}

func (a *App) remember(l []Contact) {
	a.out.mu.Lock()
	defer a.out.mu.Unlock()
	l = unique(append(l, a.wrote()...))
	if b, err := json.Marshal(l[:min(len(l), maxWrote)]); err == nil {
		a.st.SetPref(wrotePref, string(b))
	}
}

// unique keeps the first of each address, but takes a name from a later one if it has none.
func unique(l []Contact) (out []Contact) {
	at := map[string]int{}
	for _, c := range l {
		k := fold(c.Addr)
		if i, ok := at[k]; !ok {
			at[k] = len(out)
			out = append(out, c)
		} else if out[i].Name == "" {
			out[i].Name = c.Name
		}
	}
	return
}

// noAnswer is an address that nobody reads.
var noAnswer = regexp.MustCompile(`(?i)(no|not)[-_.]?(reply|answer|odpowiadaj)|nie[-_.]?odpowiadaj|bounce|mailer-daemon`)

// Contacts lists people the user wrote to, then senders that are people. Robots and spam stay out.
func (a *App) Contacts() ([]Contact, error) {
	ix, err := a.indexed()
	if err != nil {
		return nil, err
	}
	l := a.wrote()
	for _, group := range [][]int{{People}, {Single, Protected}} {
		for _, it := range ix.items {
			if slices.Contains(group, it.Group) && !it.Mine && it.Warn == "" && it.Addr != "" && !noAnswer.MatchString(it.Addr) && (group[0] == People || !classify.Service(it.Addr)) {
				l = append(l, Contact{it.Name, it.Addr})
			}
		}
	}
	l = unique(l)
	return append([]Contact{}, l[:min(len(l), maxContacts)]...), nil
}
