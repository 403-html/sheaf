package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/403-html/sheaf/internal/classify"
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
func sweeps(sweep store.Sweep, row *Row, msg *classify.Msg) bool {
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
func (a *App) typed(draft *SweepDraft) error {
	all, err := a.st.Sweeps()
	if err != nil {
		return err
	}
	var old []string
	if i := slices.IndexFunc(all, func(sweep store.Sweep) bool { return sweep.ID == draft.ID }); i >= 0 {
		old = strings.Fields(all[i].Pattern)
	} else if draft.ID != 0 {
		return ErrStale
	}
	if draft.Typed {
		draft.Pattern = strings.Join(pattern.Typed(draft.Pattern, old), " ")
	}
	return nil
}

// PreviewSweep returns the words of the subject, and the spam that the rule finds.
func (a *App) PreviewSweep(draft SweepDraft) (*Preview, error) {
	rows, _, _, err := a.rows()
	if err != nil {
		return nil, err
	}
	preview := &Preview{Words: pattern.Parse(draft.Subject), Holes: pattern.Holes(pattern.Parse(draft.Subject), []string{draft.Subject}), Examples: []string{}}
	if err := a.typed(&draft); err != nil {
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
		if row.Group != Spam {
			continue
		}
		for _, msg := range row.msgs {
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
func (a *App) MakeSweep(draft SweepDraft) (*Result, error) {
	defer a.begin()()
	sweep, err := a.checkSweep(draft)
	if err != nil {
		return nil, err
	}
	return a.makeSweep(sweep)
}

func (a *App) checkSweep(draft SweepDraft) (sweep store.Sweep, err error) {
	if err = a.typed(&draft); err != nil {
		return sweep, err
	}
	if draft.Account != 0 {
		if _, err = a.account(draft.Account); err != nil {
			return sweep, err
		}
	}
	return draft.sweep()
}

func (a *App) makeSweep(sweep store.Sweep) (*Result, error) {
	if err := a.st.AddSweep(sweep); err != nil {
		return nil, err
	}
	rows, accounts, _, err := a.rows()
	if err != nil {
		return nil, err
	}
	res := &Result{Errors: []string{}}
	for _, account := range accounts {
		moved, err := a.sweep(account, rows, []store.Sweep{sweep}, false)
		res.Deleted += moved
		if err != nil {
			res.Errors = append(res.Errors, account.Name+": "+err.Error())
		}
	}
	return res, nil
}

func (a *App) DeleteSweep(id int64) error {
	defer a.begin()()
	return a.st.DeleteSweep(id)
}

// sweep moves spam to the trash. An automatic run skips mail that the user put back.
func (a *App) sweep(account store.Account, rows []*Row, list []store.Sweep, automatic bool) (int, error) {
	undone := map[string]bool{}
	if automatic {
		var err error
		if undone, err = a.st.Undone(account.ID); err != nil {
			return 0, err
		}
	}
	jobs := make([]job, len(list))
	for i, sweep := range list {
		who := sweep.Value
		if sweep.Field == "any" {
			who = "Any sender"
		}
		jobs[i].title, jobs[i].rule = who+": "+sweep.Pattern, fmt.Sprint("s", sweep.ID)
	}
	for _, row := range rows {
		if row.Group != Spam {
			continue
		}
		for _, msg := range row.msgs {
			if msg.Account != account.ID || undone[msg.MessageID] {
				continue
			}
			if i := slices.IndexFunc(list, func(sweep store.Sweep) bool { return sweeps(sweep, row, msg) }); i >= 0 {
				jobs[i].msgs = append(jobs[i].msgs, msg)
			}
		}
	}
	return a.move(account, jobs, automatic, store.ToTrash)
}
