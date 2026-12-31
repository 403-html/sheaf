package app

import (
	"errors"
	"log"
	"slices"
	"time"

	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

// Step is one click in the queue of the page.
type Step struct {
	Do      string  `json:"do"` // archive, delete, spam, toinbox, decide, rule, group, forget, or undo
	IDs     []int64 `json:"ids"`
	Account int64   `json:"account"`
	Key     string  `json:"key"`
	Action  string  `json:"action"`
	Seen    int     `json:"seen"` // mails in the row when the user clicked
	Rule    Timed   `json:"rule"`
	ID      int64   `json:"id"`
	Sender  string  `json:"sender"`
	Pattern string  `json:"pattern"`
	To      string  `json:"to"`
	Forget  Forget  `json:"forget"`
}

// Forget names one decision of the user to remove. Only one field is set.
type Forget struct {
	Rule  int64       `json:"rule"`
	Sweep int64       `json:"sweep"`
	Mark  *store.Mark `json:"mark"`
	Left  *struct{ Kind, Sender string }
	Word  *struct {
		Name, Word string
		Except     bool
	}
}

const maxSteps = 500

// batch collects the accounts to read again after the last step.
type batch struct{ dirty map[int64]store.Account }

// idle is how long an unused connection stays open. Some servers refuse many logins in a row.
const idle = 2 * time.Minute

// pool keeps one connection for each account. Only the owner of op uses it.
type pool struct {
	open  map[int64]*mailbox.Session
	timer *time.Timer
}

func (a *App) hangUp() {
	for id, s := range a.pool.open {
		s.Close()
		delete(a.pool.open, id)
	}
}

// lease returns the open connection of an account, or a new one. Call release after use.
func (a *App) lease(ac store.Account) (s *mailbox.Session, release func(), err error) {
	p := &a.pool
	if s = p.open[ac.ID]; s != nil && !s.Alive() {
		s.Close()
		delete(p.open, ac.ID)
		s = nil
	}
	if s == nil {
		if s, err = a.open(ac); err != nil {
			return nil, nil, err
		}
		if p.open == nil {
			p.open = map[int64]*mailbox.Session{}
			p.timer = time.AfterFunc(idle, a.rest)
		}
		p.open[ac.ID] = s
	}
	return s, func() { p.timer.Reset(idle) }, nil
}

// rest closes the connections that nobody used for a while.
func (a *App) rest() {
	if !a.op.TryLock() {
		return // the running task starts the wait again
	}
	defer a.op.Unlock()
	a.hangUp()
}

// resync reads the account again. In a batch, this happens once at the end.
func (a *App) resync(ac store.Account) error {
	if a.batch != nil {
		a.batch.dirty[ac.ID] = ac
		return nil
	}
	_, err := a.sync(ac)
	return err
}

// Batch runs the steps in order. A failed step does not stop the next ones.
func (a *App) Batch(steps []Step) ([]*Result, error) {
	if len(steps) == 0 || len(steps) > maxSteps {
		return nil, errors.New("Unknown action")
	}
	left := int64(len(steps))
	a.queued.Add(left)
	defer func() { a.queued.Add(-left) }()
	defer a.begin()()
	a.batch = &batch{map[int64]store.Account{}}
	defer func() { a.batch = nil }()
	out := make([]*Result, len(steps))
	for i := 0; i < len(steps); {
		a.index.drop() // the step before changed the lists
		n, at := together(steps[i:]), time.Now()
		rs, errs := a.steps(steps[i : i+n])
		for k, r := range rs {
			if r == nil {
				r = &Result{Errors: []string{}}
			}
			if errs[k] != nil {
				r.Errors = append(r.Errors, errs[k].Error())
			}
			out[i+k] = r
		}
		note(steps[i:i+n], out[i:i+n], time.Since(at))
		i += n
		left -= int64(n)
		a.queued.Add(-int64(n))
	}
	last := out[len(out)-1]
	for _, ac := range a.batch.dirty {
		if _, err := a.sync(ac); err != nil {
			last.Errors = append(last.Errors, ac.Name+": "+err.Error())
		}
	}
	return out, nil
}

// together counts the first steps that can go to the mail server in one move.
// The same row twice is not possible, because the first step changes it.
func together(steps []Step) int {
	q := steps[0]
	to, moves := target(q.Action)
	if q.Do != "rule" && !(q.Do == "decide" && moves) {
		return 1
	}
	seen := map[string]bool{}
	for i, x := range steps {
		dest, ok := target(x.Action)
		key := x.Key
		if x.Do == "rule" {
			key = x.Rule.Sender + "\n" + x.Rule.Pattern
		}
		if x.Do != q.Do || q.Do == "decide" && (!ok || dest != to) || seen[key] {
			return i
		}
		seen[key] = true
	}
	return len(steps)
}

func (a *App) steps(qs []Step) ([]*Result, []error) {
	if len(qs) == 1 {
		r, err := a.step(qs[0])
		return []*Result{r}, []error{err}
	}
	if qs[0].Do == "rule" {
		rules := make([]Timed, len(qs))
		for i, q := range qs {
			rules[i] = q.Rule
		}
		return a.makeAll(rules)
	}
	for i := range qs {
		qs[i].Seen = max(qs[i].Seen, 0)
	}
	return a.decideAll(qs)
}

func (a *App) step(q Step) (*Result, error) {
	switch q.Do {
	case "archive":
		return a.moveSelected(q.IDs, store.ToArchive)
	case "delete":
		return a.moveSelected(q.IDs, store.ToTrash)
	case "spam":
		return a.moveSelected(q.IDs, store.ToSpam)
	case "toinbox":
		return a.toInbox(q.IDs)
	case "decide":
		return a.decide(Request{Key: q.Key, Account: q.Account, Action: q.Action}, max(q.Seen, 0))
	case "rule":
		return a.makeTimed(q.Rule)
	case "group":
		return nil, a.setPatternGroup(q.Sender, q.Pattern, q.To)
	case "forget":
		return nil, a.forget(q.Forget)
	case "undo":
		n, miss, err := a.undo(q.ID)
		return &Result{Restored: n, Missing: miss, Errors: []string{}}, err
	}
	return nil, errors.New("Unknown action")
}

// note writes one line for a joined step: numbers and errors, no senders and no subjects.
func note(qs []Step, rs []*Result, took time.Duration) {
	var moved, stay int
	errs := map[string]int{}
	for _, r := range rs {
		moved += r.Archived + r.Deleted + r.Spam + r.Restored
		stay += r.Skipped + r.Held + r.Locked
		for _, e := range r.Errors {
			errs[e]++
		}
	}
	log.Printf("%s %s: steps %d, mails %d, moved %d, stay %d, errors %v, %s", qs[0].Do, qs[0].Action, len(qs), len(qs[0].IDs), moved, stay, errs, took.Round(time.Millisecond))
}

// Queued counts the steps that wait. A page asks for it after a reload.
func (a *App) Queued() int64 { return a.queued.Load() }

func (a *App) forget(f Forget) error {
	switch {
	case f.Rule != 0:
		return a.st.DeleteRule(f.Rule)
	case f.Sweep != 0:
		return a.st.DeleteSweep(f.Sweep)
	case f.Mark != nil:
		return a.st.RemoveMark(f.Mark.Kind, f.Mark.Sender, f.Mark.Mark)
	case f.Left != nil:
		return a.st.RemoveUnsub(f.Left.Kind, f.Left.Sender)
	case f.Word != nil:
		policy, err := a.st.Policy()
		if err != nil {
			return err
		}
		if !policy.Has(f.Word.Name) {
			return errors.New("Unknown rule") // removed on another page
		}
		b := policy[f.Word.Name]
		list := &b.Also
		if f.Word.Except {
			list = &b.Except
		}
		*list = slices.DeleteFunc(slices.Clone(*list), func(w string) bool { return w == f.Word.Word })
		return a.st.SetBuiltin(f.Word.Name, b)
	}
	return errors.New("Unknown action")
}
