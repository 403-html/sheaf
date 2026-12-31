package app

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/store"
)

// RuleEdit changes one saved rule. The sender stays. Without an ID it is a
// new rule for Sender, which takes the place of a rule of another type.
type RuleEdit struct {
	ID, Account             int64
	Sender, Pattern, Action string
}

const draftID = -1 // a rule that is not saved yet

// EditView shows a change before the user saves it.
type EditView struct {
	Pattern string `json:"pattern"`
	Count   int    `json:"count"` // mails that move now
}

// edited checks a change. It also works if the sender has no mail left.
func (a *App) edited(q RuleEdit) (r store.Rule, err error) {
	rules, err := a.st.Rules()
	if err != nil {
		return r, err
	}
	if i := slices.IndexFunc(rules, func(x store.Rule) bool { return x.ID == q.ID }); i >= 0 {
		r = rules[i]
	} else if q.ID != 0 {
		return r, ErrStale
	} else if r.Sender = strings.ToLower(strings.TrimSpace(q.Sender)); !strings.Contains(strings.Trim(r.Sender, "@"), "@") {
		return r, errors.New("The address is not valid")
	}
	old, days, timed := strings.Fields(r.Pattern), 0, false
	if days, timed = waits(q.Action); timed && days > maxDays {
		return r, errors.New("Use 1 to 3650 days")
	}
	group, sorts := strings.CutPrefix(q.Action, toGroup)
	switch {
	case timed:
	case sorts:
		if err := a.checkGroup(group); err != nil {
			return r, err
		}
		q.Account = 0
	case q.Action != "keep" && q.Action != "spam":
		return r, errors.New("Unknown action")
	}
	if q.Account != 0 {
		if _, err := a.account(q.Account); err != nil {
			return r, err
		}
	}
	r.Account, r.Action = q.Account, q.Action
	words := pattern.Typed(q.Pattern, old)
	// A saved rule for "all other mail" has no word, and that is right.
	if others := strings.Join(words, " ") == pattern.Others && r.Pattern == pattern.Others; others && sorts {
		words = []string{pattern.Rest}
	} else if !others {
		if err := pattern.Valid(words); err != nil {
			return r, err
		}
	}
	r.Pattern = strings.Join(words, " ")
	if r.Action == "spam" && r.Pattern == pattern.Rest {
		accounts, err := a.st.Accounts()
		if err != nil {
			return r, err
		}
		if slices.ContainsFunc(addresses(accounts), func(x string) bool { return strings.EqualFold(x, r.Sender) }) {
			return r, errors.New("This is your own address")
		}
	}
	return r, nil
}

func (a *App) PreviewEdit(q RuleEdit) (*EditView, error) {
	r, err := a.edited(q)
	if err != nil {
		return nil, err
	}
	if r.ID == 0 {
		r.ID = draftID
	}
	rows, accounts, _, err := a.rowsWith(&r)
	if err != nil {
		return nil, err
	}
	policy, err := a.st.Policy()
	if err != nil {
		return nil, err
	}
	v := &EditView{Pattern: r.Pattern}
	for _, ac := range accounts {
		jobs, err := a.ruleJobs(ac, rows, r.ID)
		if err != nil {
			return nil, err
		}
		for _, js := range jobs {
			for _, j := range js {
				for _, m := range j.msgs {
					if movable(m, policy.KeepStarred()) {
						v.Count++
					}
				}
			}
		}
	}
	return v, nil
}

// EditRule saves the change and runs the rule. Mails that it moved before stay there.
func (a *App) EditRule(q RuleEdit) (*Result, error) {
	defer a.begin()()
	r, err := a.edited(q)
	if err != nil {
		return nil, err
	}
	return a.saveRule(r)
}

func (a *App) saveRule(r store.Rule) (*Result, error) {
	if r.ID == 0 {
		msgs, e1 := a.st.Messages(store.Inbox)
		policy, e2 := a.st.Policy()
		if err := errors.Join(e1, e2); err != nil {
			return nil, err
		}
		if err := a.automate(r.Sender, msgs, policy); err != nil {
			return nil, err
		}
	}
	if err := a.st.SetRule(r); err != nil {
		return nil, err
	}
	if err := a.tidyRules(); err != nil {
		return nil, err
	}
	rows, accounts, rules, err := a.rows()
	if err != nil {
		return nil, err
	}
	res := &Result{Errors: []string{}}
	i := slices.IndexFunc(rules, func(x store.Rule) bool {
		return x.Account == r.Account && x.Sender == r.Sender && x.Pattern == r.Pattern
	})
	if i < 0 {
		return res, nil // a broader rule already does this
	}
	r.ID = rules[i].ID
	for _, ac := range accounts {
		if err := a.runRules(res, ac, rows, r.ID); err != nil {
			res.Errors = append(res.Errors, ErrLater.Error(), ac.Name+": "+err.Error())
		}
	}
	return res, nil
}

// machine treats a sender as automated, because patterns only work on such mail.
func machine(sender string, msgs []*classify.Msg, policy classify.Policy) (classify.Policy, []store.Mark) {
	policy = maps.Clone(policy)
	if b := policy["People"]; slices.Contains(b.Also, sender) {
		b.Also = slices.DeleteFunc(slices.Clone(b.Also), func(e string) bool { return e == sender })
		policy["People"] = b
	}
	var marks []store.Mark
	for _, m := range msgs {
		if m.FromAddr == sender && policy.Person(m, false) {
			marks = append(marks, store.Mark{Kind: m.Kind, Sender: sender, Mark: "automated"})
		}
	}
	return policy, marks
}

func (a *App) automate(sender string, msgs []*classify.Msg, old classify.Policy) error {
	policy, marks := machine(sender, msgs, old)
	if len(policy["People"].Also) != len(old["People"].Also) {
		if err := a.st.SetBuiltin("People", policy["People"]); err != nil {
			return err
		}
	}
	return a.st.AddMarks(marks)
}

// Swap puts one new rule in the place of an old rule of another type.
type Swap struct {
	Old   string // the key of the old rule, as in store.Used
	Rule  *RuleEdit
	Sweep *SweepDraft

	Group, Word string // a built-in group also takes this address, domain or word
}

// SwapRule checks the new rule first, so a mistake does not lose the old rule.
func (a *App) SwapRule(q Swap) (*Result, error) {
	defer a.begin()()
	var save func() (*Result, error)
	switch {
	case q.Rule != nil:
		q.Rule.ID = 0
		r, err := a.edited(*q.Rule)
		if err != nil {
			return nil, err
		}
		save = func() (*Result, error) { return a.saveRule(r) }
	case q.Sweep != nil:
		q.Sweep.ID = 0
		w, err := a.checkSweep(*q.Sweep)
		if err != nil {
			return nil, err
		}
		save = func() (*Result, error) { return a.makeSweep(w) }
	case q.Word != "":
		if q.Group != "Suspicious" {
			if err := a.checkGroup(q.Group); err != nil {
				return nil, err
			}
		}
		policy, err := a.st.Policy()
		if err != nil {
			return nil, err
		}
		b := policy[q.Group]
		if b.Also = slices.Clone(b.Also); !slices.Contains(b.Also, q.Word) {
			b.Also = append(b.Also, q.Word)
		}
		if err := b.Check(q.Group); err != nil {
			return nil, err
		}
		save = func() (*Result, error) { return &Result{Errors: []string{}}, a.st.SetBuiltin(q.Group, b) }
	default:
		return nil, errors.New("Unknown rule")
	}
	if err := a.dropRule(q.Old); err != nil {
		return nil, err
	}
	return save()
}

func (a *App) dropRule(key string) error {
	rules, e1 := a.st.Rules()
	sweeps, e3 := a.st.Sweeps()
	if err := errors.Join(e1, e3); err != nil {
		return err
	}
	for _, r := range rules {
		if fmt.Sprint("r", r.ID) == key {
			return a.st.DeleteRule(r.ID)
		}
	}
	for _, w := range sweeps {
		if fmt.Sprint("s", w.ID) == key {
			return a.st.DeleteSweep(w.ID)
		}
	}
	return ErrStale
}
