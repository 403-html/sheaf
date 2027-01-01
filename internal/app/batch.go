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

const doRule = "rule" // the Do of a step that makes a rule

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
	for id, session := range a.pool.open {
		session.Close()
		delete(a.pool.open, id)
	}
}

// lease returns the open connection of an account, or a new one. Call release after use.
func (a *App) lease(account store.Account) (session *mailbox.Session, release func(), err error) {
	pool := &a.pool
	if session = pool.open[account.ID]; session != nil && !session.Alive() {
		session.Close()
		delete(pool.open, account.ID)
		session = nil
	}
	if session == nil {
		if session, err = a.open(account); err != nil {
			return nil, nil, err
		}
		if pool.open == nil {
			pool.open = map[int64]*mailbox.Session{}
			pool.timer = time.AfterFunc(idle, a.rest)
		}
		pool.open[account.ID] = session
	}
	return session, func() { pool.timer.Reset(idle) }, nil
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
func (a *App) resync(account store.Account) error {
	if a.batch != nil {
		a.batch.dirty[account.ID] = account
		return nil
	}
	_, err := a.sync(account)
	return err
}

// startBatch collects the accounts that the steps change, until endBatch.
func (a *App) startBatch() { a.batch = &batch{map[int64]store.Account{}} }

func (a *App) endBatch() map[int64]store.Account {
	if a.batch == nil {
		return nil
	}
	dirty := a.batch.dirty
	a.batch = nil
	return dirty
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
	a.startBatch()
	defer a.endBatch()
	out := make([]*Result, len(steps))
	for i := 0; i < len(steps); {
		a.index.drop() // the step before changed the lists
		size, now := together(steps[i:]), time.Now()
		results, errs := a.steps(steps[i : i+size])
		for offset, result := range results {
			if result == nil {
				result = &Result{Errors: []string{}}
			}
			if errs[offset] != nil {
				result.Errors = append(result.Errors, errs[offset].Error())
			}
			out[i+offset] = result
		}
		note(steps[i:i+size], out[i:i+size], time.Since(now))
		i += size
		left -= int64(size)
		a.queued.Add(-int64(size))
	}
	last := out[len(out)-1]
	for _, account := range a.endBatch() {
		if _, err := a.sync(account); err != nil {
			last.Errors = append(last.Errors, account.Name+": "+err.Error())
		}
	}
	return out, nil
}

// together counts the first steps that can go to the mail server in one move.
// The same row twice is not possible, because the first step changes it.
func together(steps []Step) int {
	step := steps[0]
	to, moves := target(step.Action)
	if step.Do != doRule && !(step.Do == "decide" && moves) {
		return 1
	}
	seen := map[string]bool{}
	for i, next := range steps {
		dest, ok := target(next.Action)
		key := next.Key
		if next.Do == doRule {
			key = next.Rule.Sender + "\n" + next.Rule.Pattern
		}
		if next.Do != step.Do || step.Do == "decide" && (!ok || dest != to) || seen[key] {
			return i
		}
		seen[key] = true
	}
	return len(steps)
}

func (a *App) steps(steps []Step) ([]*Result, []error) {
	if len(steps) == 1 {
		result, err := a.step(steps[0])
		return []*Result{result}, []error{err}
	}
	if steps[0].Do == doRule {
		rules := make([]Timed, len(steps))
		for i, step := range steps {
			rules[i] = step.Rule
		}
		return a.makeAll(rules)
	}
	requests := make([]Request, len(steps))
	for i, step := range steps {
		requests[i] = step.request()
	}
	return a.decideAll(requests)
}

func (s Step) request() Request {
	return Request{Key: s.Key, Account: s.Account, Action: s.Action, Seen: max(s.Seen, 0)}
}

func (a *App) step(step Step) (*Result, error) {
	switch step.Do {
	case store.DoArchive:
		return a.moveSelected(step.IDs, store.ToArchive)
	case "delete":
		return a.moveSelected(step.IDs, store.ToTrash)
	case store.DoSpam:
		return a.moveSelected(step.IDs, store.ToSpam)
	case "toinbox":
		return a.toInbox(step.IDs)
	case "decide":
		return a.decide(step.request())
	case doRule:
		return a.makeTimed(step.Rule)
	case "group":
		return nil, a.setPatternGroup(step.Sender, step.Pattern, step.To)
	case "forget":
		return nil, a.forget(step.Forget)
	case "undo":
		undone, miss, err := a.undo(step.ID)
		return &Result{Restored: undone, Missing: miss, Errors: []string{}}, err
	}
	return nil, errors.New("Unknown action")
}

// note writes one line for a joined step: numbers and errors, no senders and no subjects.
func note(steps []Step, results []*Result, took time.Duration) {
	var moved, stay int
	errs := map[string]int{}
	for _, result := range results {
		moved += result.Archived + result.Deleted + result.Spam + result.Restored
		stay += result.Skipped + result.Held + result.Locked
		for _, problem := range result.Errors {
			errs[problem]++
		}
	}
	log.Printf("%s %s: steps %d, mails %d, moved %d, stay %d, errors %v, %s", steps[0].Do, steps[0].Action, len(steps), len(steps[0].IDs), moved, stay, errs, took.Round(time.Millisecond))
}

// Queued counts the steps that wait. A page asks for it after a reload.
func (a *App) Queued() int64 { return a.queued.Load() }

func (a *App) forget(forget Forget) error {
	switch {
	case forget.Rule != 0:
		return a.st.DeleteRule(forget.Rule)
	case forget.Sweep != 0:
		return a.st.DeleteSweep(forget.Sweep)
	case forget.Mark != nil:
		return a.st.RemoveMark(forget.Mark.Kind, forget.Mark.Sender, forget.Mark.Mark)
	case forget.Left != nil:
		return a.st.RemoveUnsub(forget.Left.Kind, forget.Left.Sender)
	case forget.Word != nil:
		policy, err := a.st.Policy()
		if err != nil {
			return err
		}
		if !policy.Has(forget.Word.Name) {
			return errors.New("Unknown rule") // removed on another page
		}
		builtin := policy[forget.Word.Name]
		list := &builtin.Also
		if forget.Word.Except {
			list = &builtin.Except
		}
		*list = slices.DeleteFunc(slices.Clone(*list), func(word string) bool { return word == forget.Word.Word })
		return a.st.SetBuiltin(forget.Word.Name, builtin)
	}
	return errors.New("Unknown action")
}
