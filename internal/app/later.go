package app

import (
	"cmp"
	"errors"
	"fmt"
	"math"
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
func ruleOf(row *Row, account int64) (id int64, action string) {
	if row.Group != Patterned {
		return 0, ""
	}
	decision := row.Decisions[account]
	return decision.RuleID, decision.Action
}

// due lists the mails of one account that a rule archives now.
func (a *App) due(account store.Account, row *Row, days int, undone, off map[string]bool) []*classify.Msg {
	free := row.Pattern == pattern.Rest && row.Decisions[account.ID].Action == store.DoSpam
	limit := time.Now().AddDate(0, 0, -days).Unix()
	return slices.DeleteFunc(slices.Clone(row.msgs), func(msg *classify.Msg) bool {
		return msg.Account != account.ID || off[msg.Folder] || undone[msg.MessageID] || row.locked[msg] && !free || days > 0 && msg.Date > limit
	})
}

func (a *App) checkTimed(timed Timed, rows []*Row) error {
	if timed.Days < 0 || timed.Days > maxDays {
		return errors.New("Use 1 to 3650 days")
	}
	if timed.Account != 0 {
		if _, err := a.account(timed.Account); err != nil {
			return err
		}
	}
	if timed.Spam && timed.Days != 0 {
		return errors.New("Unknown rule")
	}
	if timed.Spam && timed.Pattern == pattern.Rest {
		return a.checkBan(timed.Sender)
	}
	if !slices.ContainsFunc(rows, func(row *Row) bool {
		return row.Group == Patterned && row.Sender == timed.Sender && row.Pattern == timed.Pattern
	}) {
		return ErrStale
	}
	return nil
}

func (a *App) checkBan(sender string) error {
	if err := a.checkNotMine(sender); err != nil {
		return err
	}
	_, err := a.from(sender)
	return err
}

// MakeTimed saves the rule and archives what is due. The user can undo that.
func (a *App) MakeTimed(timed Timed) (*Result, error) {
	defer a.begin()()
	return a.makeTimed(timed)
}

func (a *App) makeTimed(timed Timed) (*Result, error) {
	results, errs := a.makeAll([]Timed{timed})
	return results[0], errs[0]
}

// makeAll saves several rules, then moves the mails of all of them together.
// The first saved rule carries the numbers of all moved mails.
func (a *App) makeAll(timed []Timed) ([]*Result, []error) {
	out, errs := make([]*Result, len(timed)), make([]error, len(timed))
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
	for i, one := range timed {
		errs[i] = a.saveTimed(one, rows)
	}
	rows, _, rules, err := a.rows()
	if err != nil {
		return fail(err)
	}
	var res *Result
	ids := map[int64][]int64{} // the rules of each account
	for i, one := range timed {
		if errs[i] != nil {
			continue
		}
		id := savedID(rules, one.rule())
		if id == 0 {
			errs[i] = ErrStale
			continue
		}
		out[i] = &Result{Errors: []string{}}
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
		if err := a.runRules(res, account, rows, ids[account.ID]...); err != nil {
			res.Errors = append(res.Errors, ErrLater.Error(), account.Name+": "+err.Error())
		}
	}
	return out, errs
}

// saveTimed saves a rule. A rule for one exact pattern is a clear choice, so it also takes the lock away.
func (a *App) saveTimed(one Timed, rows []*Row) error {
	if err := a.checkTimed(one, rows); err != nil {
		return err
	}
	for _, row := range rows {
		if !wide(one.Pattern) && row.Group == Patterned && row.Sender == one.Sender && row.Pattern == one.Pattern {
			if err := a.unlock(row); err != nil {
				return err
			}
		}
	}
	return a.st.SetRule(one.rule())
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

// runRules runs the rules of one account, or only one rule for the user.
func (a *App) runRules(res *Result, account store.Account, rows []*Row, only ...int64) error {
	jobs, err := a.ruleJobs(account, rows, only...)
	if err != nil {
		return err
	}
	for _, to := range []int{store.ToArchive, store.ToSpam} {
		moved, err := a.move(account, jobs[to], len(only) == 0, to)
		res.count(to, moved)
		if err != nil {
			return err
		}
	}
	return nil
}

// ruleJobs lists what the rules move now, for each target.
func (a *App) ruleJobs(account store.Account, rows []*Row, only ...int64) (map[int][]job, error) {
	undone, err := a.st.Undone(account.ID)
	if err != nil {
		return nil, err
	}
	off := ruleless(account)
	jobs := map[int][]job{}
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
		jobs[to] = append(jobs[to], job{title: row.Sender + ": " + row.Pattern, rule: fmt.Sprint("r", id), msgs: a.due(account, row, days, undone, off)})
	}
	return jobs, nil
}

// ReadAll marks all mails of a view as read. It returns their ids for undo.
func (a *App) ReadAll(filter Filter) ([]int64, error) {
	filter.Unread, filter.Offset, filter.Limit = true, 0, math.MaxInt32
	found, err := a.List(filter)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for _, item := range found.Items {
		if item.Group != Spam {
			ids = append(ids, item.ID)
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
