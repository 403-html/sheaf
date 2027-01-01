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

// RuleEdit changes one saved rule. The sender stays. Without an ID it is a
// new rule for Sender, which takes the place of a rule of another type.
type RuleEdit struct {
	ID, Account             int64
	Sender, Pattern, Action string
}

// EditView shows a change before the user saves it.
type EditView struct {
	Pattern string `json:"pattern"`
	Count   int    `json:"count"` // mails that move now
}

// edited checks a change. It also works if the sender has no mail left.
func (r *Rules) edited(edit RuleEdit) (rule store.Rule, err error) {
	if rule, err = r.ruleToEdit(edit); err != nil {
		return rule, err
	}
	sorts := strings.HasPrefix(edit.Action, groups.ToGroup)
	if err := r.checkAction(edit.Action); err != nil {
		return rule, err
	}
	if sorts {
		edit.Account = 0
	}
	if edit.Account != 0 {
		if _, err := r.Account(edit.Account); err != nil {
			return rule, err
		}
	}
	rule.Account, rule.Action = edit.Account, edit.Action
	words := pattern.Typed(edit.Pattern, strings.Fields(rule.Pattern))
	// A saved rule for "all other mail" has no word, and that is right.
	if others := strings.Join(words, " ") == pattern.Others && rule.Pattern == pattern.Others; others && sorts {
		words = []string{pattern.Rest}
	} else if !others {
		if err := pattern.Valid(words); err != nil {
			return rule, err
		}
	}
	rule.Pattern = strings.Join(words, " ")
	if groups.Bans(rule) {
		return rule, r.checkNotMine(rule.Sender)
	}
	return rule, nil
}

// ruleToEdit finds the saved rule, or starts a new one if the number is 0.
func (r *Rules) ruleToEdit(edit RuleEdit) (rule store.Rule, err error) {
	rules, err := r.Store.Rules()
	if err != nil {
		return rule, err
	}
	if i := slices.IndexFunc(rules, func(other store.Rule) bool { return other.ID == edit.ID }); i >= 0 {
		return rules[i], nil
	}
	if edit.ID != 0 {
		return rule, core.ErrStale
	}
	rule.Sender = strings.ToLower(strings.TrimSpace(edit.Sender))
	if !strings.Contains(strings.Trim(rule.Sender, "@"), "@") {
		return rule, errors.New("The address is not valid")
	}
	return rule, nil
}

func (r *Rules) checkAction(action string) error {
	if days, isTimed := waits(action); isTimed {
		if days > maxDays {
			return errors.New("Use 1 to 3650 days")
		}
		return nil
	}
	if group, sorts := strings.CutPrefix(action, groups.ToGroup); sorts {
		return r.CheckGroup(group)
	}
	if action != store.DoKeep && action != store.DoSpam {
		return errors.New("Unknown action")
	}
	return nil
}

func (r *Rules) checkNotMine(sender string) error {
	accounts, err := r.Store.Accounts()
	if err == nil && slices.ContainsFunc(groups.Addresses(accounts), func(address string) bool { return strings.EqualFold(address, sender) }) {
		return errors.New("This is your own address")
	}
	return err
}

func (r *Rules) PreviewEdit(edit RuleEdit) (*EditView, error) {
	rule, err := r.edited(edit)
	if err != nil {
		return nil, err
	}
	if rule.ID == 0 {
		rule.ID = core.DraftID
	}
	rows, accounts, _, err := r.RowsWith(&rule)
	if err != nil {
		return nil, err
	}
	policy, err := r.Store.Policy()
	if err != nil {
		return nil, err
	}
	view := &EditView{Pattern: rule.Pattern}
	for _, account := range accounts {
		jobs, err := r.ruleJobs(account, rows, rule.ID)
		if err != nil {
			return nil, err
		}
		for _, list := range jobs {
			for _, job := range list {
				for _, msg := range job.Msgs {
					if core.Movable(msg, policy.KeepStarred()) {
						view.Count++
					}
				}
			}
		}
	}
	return view, nil
}

// EditRule saves the change and runs the rule. Mails that it moved before stay there.
func (r *Rules) EditRule(edit RuleEdit) (*core.Result, error) {
	defer r.Begin()()
	rule, err := r.edited(edit)
	if err != nil {
		return nil, err
	}
	return r.saveRule(rule)
}

func (r *Rules) saveRule(rule store.Rule) (*core.Result, error) {
	if rule.ID == 0 {
		msgs, msgsErr := r.Store.Messages(store.Inbox)
		policy, policyErr := r.Store.Policy()
		if err := errors.Join(msgsErr, policyErr); err != nil {
			return nil, err
		}
		if err := r.automate(rule.Sender, msgs, policy); err != nil {
			return nil, err
		}
	}
	if err := r.Store.SetRule(rule); err != nil {
		return nil, err
	}
	if err := r.TidyRules(); err != nil {
		return nil, err
	}
	rows, accounts, rules, err := r.Rows()
	if err != nil {
		return nil, err
	}
	res := &core.Result{Errors: []string{}}
	i := slices.IndexFunc(rules, func(old store.Rule) bool {
		return old.Account == rule.Account && old.Sender == rule.Sender && old.Pattern == rule.Pattern
	})
	if i < 0 {
		return res, nil // a broader rule already does this
	}
	rule.ID = rules[i].ID
	for _, account := range accounts {
		if err := r.RunRules(res, account, rows, rule.ID); err != nil {
			res.Errors = append(res.Errors, core.ErrLater.Error(), account.Name+": "+err.Error())
		}
	}
	return res, nil
}

func (r *Rules) automate(sender string, msgs []*classify.Msg, old classify.Policy) error {
	policy, marks := groups.Machine(sender, msgs, old)
	if len(policy[classify.NamePeople].Also) != len(old[classify.NamePeople].Also) {
		if err := r.Store.SetBuiltin(classify.NamePeople, policy[classify.NamePeople]); err != nil {
			return err
		}
	}
	return r.Store.AddMarks(marks)
}

// Swap puts one new rule in the place of an old rule of another type.
type Swap struct {
	Old   string // the key of the old rule, as in store.Used
	Rule  *RuleEdit
	Sweep *SweepDraft

	Group, Word string // a built-in group also takes this address, domain or word
}

// SwapRule checks the new rule first, so a mistake does not lose the old rule.
func (r *Rules) SwapRule(swap Swap) (*core.Result, error) {
	defer r.Begin()()
	var save func() (*core.Result, error)
	switch {
	case swap.Rule != nil:
		swap.Rule.ID = 0
		rule, err := r.edited(*swap.Rule)
		if err != nil {
			return nil, err
		}
		save = func() (*core.Result, error) { return r.saveRule(rule) }
	case swap.Sweep != nil:
		swap.Sweep.ID = 0
		sweep, err := r.checkSweep(*swap.Sweep)
		if err != nil {
			return nil, err
		}
		save = func() (*core.Result, error) { return r.makeSweep(sweep) }
	case swap.Word != "":
		if swap.Group != classify.NameSuspicious {
			if err := r.CheckGroup(swap.Group); err != nil {
				return nil, err
			}
		}
		policy, err := r.Store.Policy()
		if err != nil {
			return nil, err
		}
		builtin := policy[swap.Group]
		if builtin.Also = slices.Clone(builtin.Also); !slices.Contains(builtin.Also, swap.Word) {
			builtin.Also = append(builtin.Also, swap.Word)
		}
		if err := builtin.Check(swap.Group); err != nil {
			return nil, err
		}
		save = func() (*core.Result, error) {
			return &core.Result{Errors: []string{}}, r.Store.SetBuiltin(swap.Group, builtin)
		}
	default:
		return nil, errors.New("Unknown rule")
	}
	if err := r.dropRule(swap.Old); err != nil {
		return nil, err
	}
	return save()
}

func (r *Rules) dropRule(key string) error {
	rules, rulesErr := r.Store.Rules()
	sweeps, sweepsErr := r.Store.Sweeps()
	if err := errors.Join(rulesErr, sweepsErr); err != nil {
		return err
	}
	for _, rule := range rules {
		if fmt.Sprint("r", rule.ID) == key {
			return r.Store.DeleteRule(rule.ID)
		}
	}
	for _, sweep := range sweeps {
		if fmt.Sprint("s", sweep.ID) == key {
			return r.Store.DeleteSweep(sweep.ID)
		}
	}
	return core.ErrStale
}
