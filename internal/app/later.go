package app

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/store"
)

const (
	afterDays = "after:" // the action of a rule that archives later
	maxDays   = 3650
)

// Timed is a rule for one pattern. Zero days means at once.
type Timed struct {
	Account         int64
	Sender, Pattern string
	Days            int
	Spam            bool // the spam folder, not the archive
}

func (q Timed) rule() store.Rule {
	r := store.Rule{Account: q.Account, Sender: q.Sender, Pattern: q.Pattern, Action: "archive"}
	if q.Spam {
		r.Action = "spam"
	} else if q.Days > 0 {
		r.Action = afterDays + strconv.Itoa(q.Days)
	}
	return r
}

// waits returns the days before a rule archives a mail. False: it never does.
func waits(action string) (int, bool) {
	if action == "archive" {
		return 0, true
	}
	n, ok := strings.CutPrefix(action, afterDays)
	days, err := strconv.Atoi(n)
	return days, ok && err == nil && days > 0
}

// ruleOf finds the rule for a pattern.
func ruleOf(r *Row, account int64) (id int64, action string) {
	if r.Group != Patterned {
		return 0, ""
	}
	d := r.Decisions[account]
	return d.RuleID, d.Action
}

// due lists the mails of one account that a rule archives now.
func (a *App) due(ac store.Account, r *Row, days int, undone, off map[string]bool) []*classify.Msg {
	free := r.Pattern == pattern.Rest && r.Decisions[ac.ID].Action == "spam"
	limit := time.Now().AddDate(0, 0, -days).Unix()
	return slices.DeleteFunc(slices.Clone(r.msgs), func(m *classify.Msg) bool {
		return m.Account != ac.ID || off[m.Folder] || undone[m.MessageID] || r.locked[m] && !free || days > 0 && m.Date > limit
	})
}

func (a *App) checkTimed(q Timed, rows []*Row) error {
	if q.Days < 0 || q.Days > maxDays {
		return errors.New("Use 1 to 3650 days")
	}
	if q.Account != 0 {
		if _, err := a.account(q.Account); err != nil {
			return err
		}
	}
	if q.Spam && q.Days != 0 {
		return errors.New("Unknown rule")
	}
	if q.Spam && q.Pattern == pattern.Rest {
		return a.checkBan(q.Sender)
	}
	if !slices.ContainsFunc(rows, func(r *Row) bool { return r.Group == Patterned && r.Sender == q.Sender && r.Pattern == q.Pattern }) {
		return ErrStale
	}
	return nil
}

func (a *App) checkBan(sender string) error {
	accounts, err := a.st.Accounts()
	if err != nil {
		return err
	}
	if slices.ContainsFunc(addresses(accounts), func(x string) bool { return strings.EqualFold(x, sender) }) {
		return errors.New("This is your own address")
	}
	_, err = a.from(sender)
	return err
}

// MakeTimed saves the rule and archives what is due. The user can undo that.
func (a *App) MakeTimed(q Timed) (*Result, error) {
	defer a.begin()()
	return a.makeTimed(q)
}

func (a *App) makeTimed(q Timed) (*Result, error) {
	rs, errs := a.makeAll([]Timed{q})
	return rs[0], errs[0]
}

// makeAll saves several rules, then moves the mails of all of them together.
// The first saved rule carries the numbers of all moved mails.
func (a *App) makeAll(qs []Timed) ([]*Result, []error) {
	out, errs := make([]*Result, len(qs)), make([]error, len(qs))
	fail := func(err error) ([]*Result, []error) {
		for i := range errs {
			if errs[i] == nil {
				errs[i] = err
			}
		}
		return out, errs
	}
	rows, accounts, _, err := a.rows()
	if err != nil {
		return fail(err)
	}
	for i, q := range qs {
		if errs[i] = a.checkTimed(q, rows); errs[i] != nil {
			continue
		}
		// A rule for one exact pattern is a clear choice.
		if !wide(q.Pattern) {
			for _, r := range rows {
				if errs[i] == nil && r.Group == Patterned && r.Sender == q.Sender && r.Pattern == q.Pattern {
					errs[i] = a.unlock(r)
				}
			}
		}
		if errs[i] == nil {
			errs[i] = a.st.SetRule(q.rule())
		}
	}
	rows, _, rules, err := a.rows()
	if err != nil {
		return fail(err)
	}
	var res *Result
	ids := map[int64][]int64{} // the rules of each account
	for i, q := range qs {
		if errs[i] != nil {
			continue
		}
		w := q.rule()
		k := slices.IndexFunc(rules, func(r store.Rule) bool {
			return r.Account == w.Account && r.Sender == w.Sender && r.Pattern == w.Pattern
		})
		if k < 0 {
			errs[i] = ErrStale
			continue
		}
		out[i] = &Result{Errors: []string{}}
		if res == nil {
			res = out[i]
		}
		for _, ac := range accounts {
			if q.Account == 0 || q.Account == ac.ID {
				ids[ac.ID] = append(ids[ac.ID], rules[k].ID)
			}
		}
	}
	for _, ac := range accounts {
		if len(ids[ac.ID]) == 0 {
			continue
		}
		if err := a.runRules(res, ac, rows, ids[ac.ID]...); err != nil {
			res.Errors = append(res.Errors, ErrLater.Error(), ac.Name+": "+err.Error())
		}
	}
	return out, errs
}

// runRules runs the rules of one account, or only one rule for the user.
func (a *App) runRules(res *Result, ac store.Account, rows []*Row, only ...int64) error {
	jobs, err := a.ruleJobs(ac, rows, only...)
	if err != nil {
		return err
	}
	for _, to := range []int{store.ToArchive, store.ToSpam} {
		n, err := a.move(ac, jobs[to], len(only) == 0, to)
		res.count(to, n)
		if err != nil {
			return err
		}
	}
	return nil
}

// ruleJobs lists what the rules move now, for each target.
func (a *App) ruleJobs(ac store.Account, rows []*Row, only ...int64) (map[int][]job, error) {
	undone, err := a.st.Undone(ac.ID)
	if err != nil {
		return nil, err
	}
	off := ruleless(ac)
	jobs := map[int][]job{}
	for _, r := range rows {
		id, action := ruleOf(r, ac.ID)
		days, ok := waits(action)
		to := store.ToArchive
		if action == "spam" {
			to, ok = store.ToSpam, true
		}
		if !ok || len(only) > 0 && !slices.Contains(only, id) {
			continue
		}
		jobs[to] = append(jobs[to], job{title: r.Sender + ": " + r.Pattern, rule: fmt.Sprint("r", id), msgs: a.due(ac, r, days, undone, off)})
	}
	return jobs, nil
}

// ReadAll marks all mails of a view as read. It returns their ids for undo.
func (a *App) ReadAll(f Filter) ([]int64, error) {
	f.Unread, f.Offset, f.Limit = true, 0, 1<<30
	p, err := a.List(f)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for _, it := range p.Items {
		if it.Group != Spam {
			ids = append(ids, it.ID)
		}
	}
	if len(ids) == 0 {
		return ids, nil
	}
	return ids, a.SetFlag(ids, true, true)
}

// Rejoin forgets that the user left a sender. The sender shows again in Unsubscribe.
func (a *App) Rejoin(kind, sender string) error {
	defer a.begin()()
	return a.st.RemoveUnsub(kind, sender)
}
