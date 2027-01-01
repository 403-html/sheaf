package rules

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/groups"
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
	rule := store.Rule{Account: q.Account, Sender: q.Sender, Pattern: q.Pattern, Action: store.DoArchive}
	if q.Spam {
		rule.Action = store.DoSpam
	} else if q.Days > 0 {
		rule.Action = afterDays + strconv.Itoa(q.Days)
	}
	return rule
}

// waits returns the days before a rule archives a mail. False: it never does.
func waits(action string) (int, bool) {
	if action == store.DoArchive {
		return 0, true
	}
	after, ok := strings.CutPrefix(action, afterDays)
	days, err := strconv.Atoi(after)
	return days, ok && err == nil && days > 0
}

// ruleOf finds the rule for a pattern.
func ruleOf(row *groups.Row, account int64) (id int64, action string) {
	if row.Group != groups.Patterned {
		return 0, ""
	}
	decision := row.Decisions[account]
	return decision.RuleID, decision.Action
}

// due lists the mails of one account that a rule archives now.
func (r *Rules) due(account store.Account, row *groups.Row, days int, undone, off map[string]bool) []*classify.Msg {
	free := row.Pattern == pattern.Rest && row.Decisions[account.ID].Action == store.DoSpam
	limit := time.Now().AddDate(0, 0, -days).Unix()
	return slices.DeleteFunc(slices.Clone(row.Msgs), func(msg *classify.Msg) bool {
		return msg.Account != account.ID || off[msg.Folder] || undone[msg.MessageID] || row.Guarded[msg] && !free || days > 0 && msg.Date > limit
	})
}

func (r *Rules) checkTimed(timed Timed, rows []*groups.Row) error {
	if timed.Days < 0 || timed.Days > maxDays {
		return errors.New("Use 1 to 3650 days")
	}
	if timed.Account != 0 {
		if _, err := r.Account(timed.Account); err != nil {
			return err
		}
	}
	if timed.Spam && timed.Days != 0 {
		return errors.New("Unknown rule")
	}
	if timed.Spam && timed.Pattern == pattern.Rest {
		return r.checkBan(timed.Sender)
	}
	if !slices.ContainsFunc(rows, func(row *groups.Row) bool {
		return row.Group == groups.Patterned && row.Sender == timed.Sender && row.Pattern == timed.Pattern
	}) {
		return core.ErrStale
	}
	return nil
}

func (r *Rules) checkBan(sender string) error {
	if err := r.checkNotMine(sender); err != nil {
		return err
	}
	_, err := r.from(sender)
	return err
}

// MakeTimed saves the rule and archives what is due. The user can undo that.
func (r *Rules) MakeTimed(timed Timed) (*core.Result, error) {
	defer r.Begin()()
	return r.TimedStep(timed)
}

func (r *Rules) TimedStep(timed Timed) (*core.Result, error) {
	results, errs := r.TimedSteps([]Timed{timed})
	return results[0], errs[0]
}

// TimedSteps saves several rules, then moves the mails of all of them together.
// The first saved rule carries the numbers of all moved mails.
func (r *Rules) TimedSteps(timed []Timed) ([]*core.Result, []error) {
	out, errs := make([]*core.Result, len(timed)), make([]error, len(timed))
	fail := func(err error) ([]*core.Result, []error) {
		for i := range errs {
			if errs[i] == nil {
				errs[i] = err
			}
		}
		return out, errs
	}
	rows, accounts, _, err := r.Rows()
	if err != nil {
		return fail(err)
	}
	for i, one := range timed {
		errs[i] = r.saveTimed(one, rows)
	}
	rows, _, rules, err := r.Rows()
	if err != nil { // uncovered: the same read worked a moment ago
		return fail(err)
	}
	var res *core.Result
	ids := map[int64][]int64{} // the rules of each account
	for i, one := range timed {
		if errs[i] != nil {
			continue
		}
		id := savedID(rules, one.rule())
		if id == 0 { // uncovered: the rule was saved above
			errs[i] = core.ErrStale
			continue
		}
		out[i] = &core.Result{Errors: []string{}}
		res = cmp.Or(res, out[i])
		for _, account := range accounts {
			if one.Account == 0 || one.Account == account.ID {
				ids[account.ID] = append(ids[account.ID], id)
			}
		}
	}
	for _, account := range accounts {
		if len(ids[account.ID]) == 0 {
			continue
		}
		if err := r.RunRules(res, account, rows, ids[account.ID]...); err != nil {
			res.Errors = append(res.Errors, core.ErrLater.Error(), account.Name+": "+err.Error())
		}
	}
	return out, errs
}

// saveTimed saves a rule. A rule for one exact pattern is a clear choice, so it also takes the lock away.
func (r *Rules) saveTimed(one Timed, rows []*groups.Row) error {
	if err := r.checkTimed(one, rows); err != nil {
		return err
	}
	for _, row := range rows {
		if !groups.Wide(one.Pattern) && row.Group == groups.Patterned && row.Sender == one.Sender && row.Pattern == one.Pattern {
			if err := r.Unlock(row); err != nil {
				return err
			}
		}
	}
	return r.Store.SetRule(one.rule())
}

// savedID is 0 if the rule is not there.
func savedID(rules []store.Rule, rule store.Rule) int64 {
	i := slices.IndexFunc(rules, func(old store.Rule) bool {
		return old.Account == rule.Account && old.Sender == rule.Sender && old.Pattern == rule.Pattern
	})
	if i < 0 {
		return 0
	}
	return rules[i].ID
}

// RunRules runs the rules of one account, or only one rule for the user.
func (r *Rules) RunRules(res *core.Result, account store.Account, rows []*groups.Row, only ...int64) error {
	jobs, err := r.ruleJobs(account, rows, only...)
	if err != nil {
		return err
	}
	for _, to := range []int{store.ToArchive, store.ToSpam} {
		moved, err := r.Move(account, jobs[to], len(only) == 0, to)
		res.Count(to, moved)
		if err != nil {
			return err
		}
	}
	return nil
}

// ruleJobs lists what the rules move now, for each target.
func (r *Rules) ruleJobs(account store.Account, rows []*groups.Row, only ...int64) (map[int][]core.Job, error) {
	undone, err := r.Store.Undone(account.ID)
	if err != nil {
		return nil, err
	}
	off := core.Ruleless(account)
	jobs := map[int][]core.Job{}
	for _, row := range rows {
		id, action := ruleOf(row, account.ID)
		days, ok := waits(action)
		to := store.ToArchive
		if action == store.DoSpam {
			to, ok = store.ToSpam, true
		}
		if !ok || len(only) > 0 && !slices.Contains(only, id) {
			continue
		}
		jobs[to] = append(jobs[to], core.Job{Title: row.Sender + ": " + row.Pattern, Rule: fmt.Sprint("r", id), Msgs: r.due(account, row, days, undone, off)})
	}
	return jobs, nil
}
