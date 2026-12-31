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

func (d SweepDraft) sweep() (store.Sweep, error) {
	words := strings.Fields(d.Pattern)
	w := store.Sweep{ID: d.ID, Account: d.Account, Field: d.Field, Pattern: strings.Join(words, " ")}
	switch d.Field {
	case "sender", "domain":
		// The user can type this address.
		if w.Value = strings.ToLower(strings.TrimSpace(d.Sender)); w.Value != "" && !strings.Contains(strings.Trim(w.Value, "@"), "@") {
			return w, errors.New("The address is not valid")
		}
		if d.Field == "domain" {
			w.Value = classify.Domain(w.Value)
		}
	case "name":
		w.Value = strings.ToLower(strings.TrimSpace(d.Name))
	case "any":
		if pattern.Fixed(words) == 0 {
			return w, errors.New("Keep at least one word")
		}
		return w, pattern.Valid(words)
	default:
		return w, errors.New("Unknown action")
	}
	if w.Value == "" {
		return w, errors.New("Add an address")
	}
	return w, pattern.Valid(words)
}

// sweeps reports whether the rule takes a mail of a spam row. A sender that
// also writes to the inbox is safe, unless the rule names its address.
func sweeps(w store.Sweep, r *Row, m *classify.Msg) bool {
	if w.Account != 0 && w.Account != m.Account || r.Good && w.Field != "sender" {
		return false
	}
	switch w.Field {
	case "sender":
		if m.FromAddr != w.Value {
			return false
		}
	case "domain":
		if classify.Domain(m.FromAddr) != w.Value {
			return false
		}
	case "name":
		if strings.ToLower(strings.TrimSpace(m.FromName)) != w.Value {
			return false
		}
	}
	return pattern.MatchSpam(strings.Fields(w.Pattern), pattern.Parse(m.Subject))
}

// typed cleans a pattern that the user wrote.
func (a *App) typed(d *SweepDraft) error {
	all, err := a.st.Sweeps()
	if err != nil {
		return err
	}
	var old []string
	if i := slices.IndexFunc(all, func(w store.Sweep) bool { return w.ID == d.ID }); i >= 0 {
		old = strings.Fields(all[i].Pattern)
	} else if d.ID != 0 {
		return ErrStale
	}
	if d.Typed {
		d.Pattern = strings.Join(pattern.Typed(d.Pattern, old), " ")
	}
	return nil
}

// PreviewSweep returns the words of the subject, and the spam that the rule finds.
func (a *App) PreviewSweep(d SweepDraft) (*Preview, error) {
	rows, _, _, err := a.rows()
	if err != nil {
		return nil, err
	}
	p := &Preview{Words: pattern.Parse(d.Subject), Holes: pattern.Holes(pattern.Parse(d.Subject), []string{d.Subject}), Examples: []string{}}
	if err := a.typed(&d); err != nil {
		return nil, err
	}
	w, err := d.sweep()
	p.Value = w.Value
	if d.Typed {
		if err != nil {
			return nil, err
		}
		p.Words = strings.Fields(w.Pattern)
	}
	for _, r := range rows {
		if r.Group != Spam {
			continue
		}
		for _, m := range r.msgs {
			if d.Account != 0 && m.Account != d.Account {
				continue
			}
			p.Total++
			if err != nil || !sweeps(w, r, m) {
				continue // an incomplete rule finds nothing
			}
			p.Count++
			if s := m.FromAddr + ": " + m.Subject; len(p.Examples) < 6 && !slices.Contains(p.Examples, s) {
				p.Examples = append(p.Examples, s)
			}
		}
	}
	return p, nil
}

// MakeSweep saves the rule and moves the spam that it finds to the trash.
func (a *App) MakeSweep(d SweepDraft) (*Result, error) {
	defer a.begin()()
	w, err := a.checkSweep(d)
	if err != nil {
		return nil, err
	}
	return a.makeSweep(w)
}

func (a *App) checkSweep(d SweepDraft) (w store.Sweep, err error) {
	if err = a.typed(&d); err != nil {
		return w, err
	}
	if d.Account != 0 {
		if _, err = a.account(d.Account); err != nil {
			return w, err
		}
	}
	return d.sweep()
}

func (a *App) makeSweep(w store.Sweep) (*Result, error) {
	if err := a.st.AddSweep(w); err != nil {
		return nil, err
	}
	rows, accounts, _, err := a.rows()
	if err != nil {
		return nil, err
	}
	res := &Result{Errors: []string{}}
	for _, ac := range accounts {
		n, err := a.sweep(ac, rows, []store.Sweep{w}, false)
		res.Deleted += n
		if err != nil {
			res.Errors = append(res.Errors, ac.Name+": "+err.Error())
		}
	}
	return res, nil
}

func (a *App) DeleteSweep(id int64) error {
	defer a.begin()()
	return a.st.DeleteSweep(id)
}

// sweep moves spam to the trash. An automatic run skips mail that the user put back.
func (a *App) sweep(ac store.Account, rows []*Row, ws []store.Sweep, automatic bool) (int, error) {
	undone := map[string]bool{}
	if automatic {
		var err error
		if undone, err = a.st.Undone(ac.ID); err != nil {
			return 0, err
		}
	}
	jobs := make([]job, len(ws))
	for i, w := range ws {
		who := w.Value
		if w.Field == "any" {
			who = "Any sender"
		}
		jobs[i].title, jobs[i].rule = who+": "+w.Pattern, fmt.Sprint("s", w.ID)
	}
	for _, r := range rows {
		if r.Group != Spam {
			continue
		}
		for _, m := range r.msgs {
			if m.Account != ac.ID || undone[m.MessageID] {
				continue
			}
			if i := slices.IndexFunc(ws, func(w store.Sweep) bool { return sweeps(w, r, m) }); i >= 0 {
				jobs[i].msgs = append(jobs[i].msgs, m)
			}
		}
	}
	return a.move(ac, jobs, automatic, store.ToTrash)
}
