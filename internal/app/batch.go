package app

import (
	"errors"
	"log"
	"time"

	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/moves"
	"github.com/403-html/sheaf/internal/rules"
	"github.com/403-html/sheaf/internal/store"
)

// Step is one click in the queue of the page.
type Step struct {
	Do      string       `json:"do"` // archive, delete, spam, toinbox, decide, rule, group, forget, or undo
	IDs     []int64      `json:"ids"`
	Account int64        `json:"account"`
	Key     string       `json:"key"`
	Action  string       `json:"action"`
	Seen    int          `json:"seen"` // mails in the row when the user clicked
	Rule    rules.Timed  `json:"rule"`
	ID      int64        `json:"id"`
	Sender  string       `json:"sender"`
	Pattern string       `json:"pattern"`
	To      string       `json:"to"`
	Forget  rules.Forget `json:"forget"`
}

const doRule = "rule" // the Do of a step that makes a rule

// Batch runs the steps in order. A failed step does not stop the next ones.
func (a *App) Batch(steps []Step) ([]*core.Result, error) {
	if len(steps) == 0 || len(steps) > core.MaxSteps {
		return nil, errors.New("Unknown action")
	}
	left := int64(len(steps))
	a.queued.Add(left)
	defer func() { a.queued.Add(-left) }()
	defer a.Begin()()
	a.StartBatch()
	defer a.EndBatch()
	out := make([]*core.Result, len(steps))
	for i := 0; i < len(steps); {
		a.Lists.Drop() // the step before changed the lists
		size, now := together(steps[i:]), time.Now()
		results, errs := a.steps(steps[i : i+size])
		for offset, result := range results {
			if result == nil {
				result = &core.Result{Errors: []string{}}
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
	for _, account := range a.EndBatch() {
		if _, err := a.Sync(account); err != nil {
			last.Errors = append(last.Errors, account.Name+": "+err.Error())
		}
	}
	return out, nil
}

// together counts the first steps that can go to the mail server in one move.
// The same row twice is not possible, because the first step changes it.
func together(steps []Step) int {
	step := steps[0]
	to, canMove := moves.Target(step.Action)
	if step.Do != doRule && !(step.Do == "decide" && canMove) {
		return 1
	}
	seen := map[string]bool{}
	for i, next := range steps {
		dest, ok := moves.Target(next.Action)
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

func (a *App) steps(steps []Step) ([]*core.Result, []error) {
	if len(steps) == 1 {
		result, err := a.step(steps[0])
		return []*core.Result{result}, []error{err}
	}
	if steps[0].Do == doRule {
		rules := make([]rules.Timed, len(steps))
		for i, step := range steps {
			rules[i] = step.Rule
		}
		return a.TimedSteps(rules)
	}
	requests := make([]moves.Request, len(steps))
	for i, step := range steps {
		requests[i] = step.request()
	}
	return a.DecideSteps(requests)
}

func (s Step) request() moves.Request {
	return moves.Request{Key: s.Key, Account: s.Account, Action: s.Action, Seen: max(s.Seen, 0)}
}

func (a *App) step(step Step) (*core.Result, error) {
	switch step.Do {
	case store.DoArchive:
		return a.MoveStep(step.IDs, store.ToArchive)
	case "delete":
		return a.MoveStep(step.IDs, store.ToTrash)
	case store.DoSpam:
		return a.MoveStep(step.IDs, store.ToSpam)
	case "toinbox":
		return a.ToInboxStep(step.IDs)
	case "decide":
		return a.DecideStep(step.request())
	case doRule:
		return a.TimedStep(step.Rule)
	case "group":
		return nil, a.GroupStep(step.Sender, step.Pattern, step.To)
	case "forget":
		return nil, a.ForgetStep(step.Forget)
	case "undo":
		undone, miss, err := a.UndoStep(step.ID)
		return &core.Result{Restored: undone, Missing: miss, Errors: []string{}}, err
	}
	return nil, errors.New("Unknown action")
}

// note writes one line for a joined step: numbers and errors, no senders and no subjects.
func note(steps []Step, results []*core.Result, took time.Duration) {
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
