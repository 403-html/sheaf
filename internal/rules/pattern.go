package rules

import (
	"errors"
	"slices"
	"strings"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/store"
)

// Preview has the words of a subject, and the mails that a pattern finds.
type Preview struct {
	Words    []string       `json:"words"`
	Holes    []pattern.Hole `json:"holes"`
	Count    int            `json:"count"`
	Total    int            `json:"total"`
	Examples []string       `json:"examples"`
	Value    string         `json:"value"` // who a spam rule takes
	Spam     int            `json:"spam"`  // what "Spam always" takes with this pattern
	Stay     []string       `json:"stay"`  // some mails that a pattern for all leaves out
}

const (
	maxFits = 6
	maxStay = 4
)

// PreviewPattern returns the words of the subject if there is no pattern yet.
func (r *Rules) PreviewPattern(sender, subject, pat string, account int64) (*Preview, error) {
	msgs, err := r.from(sender)
	if err != nil {
		return nil, err
	}
	preview := &Preview{Words: strings.Fields(pat), Examples: []string{}, Stay: []string{}}
	if pat == "" {
		preview.Words = pattern.Parse(subject)
		preview.Holes = pattern.Holes(preview.Words, []string{subject})
	}
	policy, err := r.Store.Policy()
	if err != nil {
		return nil, err
	}
	for _, msg := range msgs {
		if account == 0 || msg.Account == account {
			preview.count(msg, policy, pat == pattern.Rest)
		}
	}
	return preview, nil
}

func (p *Preview) count(msg *classify.Msg, policy classify.Policy, isWhole bool) {
	p.Total++
	why := policy.Locked(msg)
	fits := why == "" && pattern.Match(p.Words, pattern.Parse(msg.Subject))
	if fits || isWhole && why != classify.NameSecurity && policy.Protected(msg) == "" {
		p.Spam++
	}
	if !fits {
		p.Stay = addNew(p.Stay, msg.Subject, maxStay)
		return
	}
	p.Count++
	p.Examples = addNew(p.Examples, msg.Subject, maxFits)
}

func addNew(list []string, entry string, most int) []string {
	if len(list) >= most || slices.Contains(list, entry) {
		return list
	}
	return append(list, entry)
}

// SetPatternGroup moves one pattern of a sender, not all its mail. "Patterns" puts it back.
func (r *Rules) SetPatternGroup(sender, pat, to string) error {
	defer r.Begin()()
	return r.GroupStep(sender, pat, to)
}

func (r *Rules) GroupStep(sender, pat, to string) error {
	// "All other mail" has no words of its own, so the whole sender moves.
	if pat == "" || pat == pattern.Others {
		return r.setGroup(sender, to)
	}
	if _, err := r.from(sender); err != nil {
		return err
	}
	words := strings.Fields(pat)
	if err := pattern.Valid(words); err != nil {
		return err
	}
	pat = strings.Join(words, " ")
	if to == groups.ToPatterns {
		rules, err := r.Store.Rules()
		if err != nil {
			return err
		}
		for _, rule := range rules {
			if rule.Sender == sender && rule.Pattern == pat && strings.HasPrefix(rule.Action, groups.ToGroup) {
				if err := r.Store.DeleteRule(rule.ID); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := r.CheckGroup(to); err != nil {
		return err
	}
	// It replaces an archive rule for the same pattern.
	return r.Store.SetRule(store.Rule{Sender: sender, Pattern: pat, Action: groups.ToGroup + to})
}

// MakePattern saves a pattern by hand, and archives the mails if asked.
func (r *Rules) MakePattern(sender, pat, action string, account int64) (*core.Result, error) {
	defer r.Begin()()
	rule := store.Rule{Account: account, Sender: sender, Pattern: strings.Join(strings.Fields(pat), " "), Action: action}
	msgs, err := r.from(sender)
	if err != nil {
		return nil, err
	}
	if err := r.checkPattern(rule); err != nil {
		return nil, err
	}
	// Patterns only work on mail from machines.
	policy, err := r.Store.Policy()
	if err != nil {
		return nil, err
	}
	if err := r.automate(sender, msgs, policy); err != nil {
		return nil, err
	}
	if err := r.Store.SetRule(rule); err != nil {
		return nil, err
	}
	if err := r.TidyRules(); err != nil {
		return nil, err
	}
	r.Lists.Drop()
	res := &core.Result{Errors: []string{}}
	to, moves := map[string]int{store.DoArchive: store.ToArchive, store.DoSpam: store.ToSpam}[action]
	if !moves {
		return res, nil
	}
	rows, accounts, _, err := r.Rows()
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(rows, func(row *groups.Row) bool {
		return row.Group == groups.Patterned && row.Sender == sender && row.Pattern == rule.Pattern
	})
	if i < 0 {
		return res, nil
	}
	jobs := map[int64][]core.Job{}
	for id, todo := range r.RowJobs(res, rows[i], accounts, core.Ask{Account: account, Rule: true, To: to}) {
		jobs[id] = []core.Job{todo}
	}
	r.MoveJobs(accounts, jobs, to, func(int64, int) *core.Result { return res })
	return res, nil
}

func (r *Rules) checkPattern(rule store.Rule) error {
	if err := pattern.Valid(strings.Fields(rule.Pattern)); err != nil {
		return err
	}
	if rule.Action != store.DoArchive && rule.Action != store.DoKeep && rule.Action != store.DoSpam {
		return errors.New("Unknown action")
	}
	if groups.Bans(rule) {
		if err := r.checkBan(rule.Sender); err != nil {
			return err
		}
	}
	if rule.Account == 0 {
		return nil
	}
	_, err := r.Account(rule.Account)
	return err
}
