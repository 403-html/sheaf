package rules

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/store"
)

// SweepDraft describes a "delete always" rule for spam, made from one mail.
type SweepDraft struct {
	ID                                    int64 // the rule that it changes, or 0
	Field, Sender, Name, Subject, Pattern string
	Account                               int64
	Typed                                 bool // the user wrote the pattern as text
}

const byDomain = "domain" // the field of a rule for all senders of one domain

func (d SweepDraft) sweep() (store.Sweep, error) {
	words := strings.Fields(d.Pattern)
	sweep := store.Sweep{ID: d.ID, Account: d.Account, Field: d.Field, Pattern: strings.Join(words, " ")}
	switch d.Field {
	case "sender", byDomain:
		// The user can type this address.
		if sweep.Value = strings.ToLower(strings.TrimSpace(d.Sender)); sweep.Value != "" && !strings.Contains(strings.Trim(sweep.Value, "@"), "@") {
			return sweep, errors.New("The address is not valid")
		}
		if d.Field == byDomain {
			sweep.Value = classify.Domain(sweep.Value)
		}
	case "name":
		sweep.Value = strings.ToLower(strings.TrimSpace(d.Name))
	case "any":
		if pattern.Fixed(words) == 0 {
			return sweep, errors.New("Keep at least one word")
		}
		return sweep, pattern.Valid(words)
	default:
		return sweep, errors.New("Unknown action")
	}
	if sweep.Value == "" {
		return sweep, errors.New("Add an address")
	}
	return sweep, pattern.Valid(words)
}

// sweeps reports whether the rule takes a mail of a spam row. A sender that
// also writes to the inbox is safe, unless the rule names its address.
func sweeps(sweep store.Sweep, row *groups.Row, msg *classify.Msg) bool {
	if sweep.Account != 0 && sweep.Account != msg.Account || row.Good && sweep.Field != "sender" {
		return false
	}
	switch sweep.Field {
	case "sender":
		if msg.FromAddr != sweep.Value {
			return false
		}
	case byDomain:
		if classify.Domain(msg.FromAddr) != sweep.Value {
			return false
		}
	case "name":
		if strings.ToLower(strings.TrimSpace(msg.FromName)) != sweep.Value {
			return false
		}
	}
	return pattern.MatchSpam(strings.Fields(sweep.Pattern), pattern.Parse(msg.Subject))
}

// typed cleans a pattern that the user wrote.
func (r *Rules) typed(draft *SweepDraft) error {
	all, err := r.Store.Sweeps()
	if err != nil {
		return err
	}
	var old []string
	if i := slices.IndexFunc(all, func(sweep store.Sweep) bool { return sweep.ID == draft.ID }); i >= 0 {
		old = strings.Fields(all[i].Pattern)
	} else if draft.ID != 0 {
		return core.ErrStale
	}
	if draft.Typed {
		draft.Pattern = strings.Join(pattern.Typed(draft.Pattern, old), " ")
	}
	return nil
}

// PreviewSweep returns the words of the subject, and the spam that the rule finds.
func (r *Rules) PreviewSweep(draft SweepDraft) (*Preview, error) {
	rows, _, _, err := r.Rows()
	if err != nil {
		return nil, err
	}
	preview := &Preview{Words: pattern.Parse(draft.Subject), Holes: pattern.Holes(pattern.Parse(draft.Subject), []string{draft.Subject}), Examples: []string{}}
	if err := r.typed(&draft); err != nil {
		return nil, err
	}
	sweep, err := draft.sweep()
	preview.Value = sweep.Value
	if draft.Typed {
		if err != nil {
			return nil, err
		}
		preview.Words = strings.Fields(sweep.Pattern)
	}
	for _, row := range rows {
		if row.Group != groups.Spam {
			continue
		}
		for _, msg := range row.Msgs {
			if draft.Account != 0 && msg.Account != draft.Account {
				continue
			}
			preview.Total++
			if err != nil || !sweeps(sweep, row, msg) {
				continue // an incomplete rule finds nothing
			}
			preview.Count++
			if example := msg.FromAddr + ": " + msg.Subject; len(preview.Examples) < 6 && !slices.Contains(preview.Examples, example) {
				preview.Examples = append(preview.Examples, example)
			}
		}
	}
	return preview, nil
}

// MakeSweep saves the rule and moves the spam that it finds to the trash.
func (r *Rules) MakeSweep(draft SweepDraft) (*core.Result, error) {
	defer r.Begin()()
	sweep, err := r.checkSweep(draft)
	if err != nil {
		return nil, err
	}
	return r.makeSweep(sweep)
}

func (r *Rules) checkSweep(draft SweepDraft) (sweep store.Sweep, err error) {
	if err = r.typed(&draft); err != nil {
		return sweep, err
	}
	if draft.Account != 0 {
		if _, err = r.Account(draft.Account); err != nil {
			return sweep, err
		}
	}
	return draft.sweep()
}

func (r *Rules) makeSweep(sweep store.Sweep) (*core.Result, error) {
	if err := r.Store.AddSweep(sweep); err != nil {
		return nil, err
	}
	rows, accounts, _, err := r.Rows()
	if err != nil {
		return nil, err
	}
	res := &core.Result{Errors: []string{}}
	for _, account := range accounts {
		moved, err := r.RunSweeps(account, rows, []store.Sweep{sweep}, false)
		res.Deleted += moved
		if err != nil {
			res.Errors = append(res.Errors, account.Name+": "+err.Error())
		}
	}
	return res, nil
}

func (r *Rules) DeleteSweep(id int64) error {
	defer r.Begin()()
	return r.Store.DeleteSweep(id)
}

// RunSweeps moves spam to the trash. An automatic run skips mail that the user put back.
func (r *Rules) RunSweeps(account store.Account, rows []*groups.Row, list []store.Sweep, automatic bool) (int, error) {
	undone := map[string]bool{}
	if automatic {
		var err error
		if undone, err = r.Store.Undone(account.ID); err != nil {
			return 0, err
		}
	}
	jobs := make([]core.Job, len(list))
	for i, sweep := range list {
		who := sweep.Value
		if sweep.Field == "any" {
			who = "Any sender"
		}
		jobs[i].Title, jobs[i].Rule = who+": "+sweep.Pattern, fmt.Sprint("s", sweep.ID)
	}
	for _, row := range rows {
		if row.Group != groups.Spam {
			continue
		}
		for _, msg := range row.Msgs {
			if msg.Account != account.ID || undone[msg.MessageID] {
				continue
			}
			if i := slices.IndexFunc(list, func(sweep store.Sweep) bool { return sweeps(sweep, row, msg) }); i >= 0 {
				jobs[i].Msgs = append(jobs[i].Msgs, msg)
			}
		}
	}
	return r.Move(account, jobs, automatic, store.ToTrash)
}
