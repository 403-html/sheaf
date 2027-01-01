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
func (a *App) edited(edit RuleEdit) (rule store.Rule, err error) {
	if rule, err = a.ruleToEdit(edit); err != nil {
		return rule, err
	}
	sorts := strings.HasPrefix(edit.Action, toGroup)
	if err := a.checkAction(edit.Action); err != nil {
		return rule, err
	}
	if sorts {
		edit.Account = 0
	}
	if edit.Account != 0 {
		if _, err := a.account(edit.Account); err != nil {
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
	if bans(rule) {
		return rule, a.checkNotMine(rule.Sender)
	}
	return rule, nil
}

// ruleToEdit finds the saved rule, or starts a new one if the number is 0.
func (a *App) ruleToEdit(edit RuleEdit) (rule store.Rule, err error) {
	rules, err := a.st.Rules()
	if err != nil {
		return rule, err
	}
	if i := slices.IndexFunc(rules, func(other store.Rule) bool { return other.ID == edit.ID }); i >= 0 {
		return rules[i], nil
	}
	if edit.ID != 0 {
		return rule, ErrStale
	}
	rule.Sender = strings.ToLower(strings.TrimSpace(edit.Sender))
	if !strings.Contains(strings.Trim(rule.Sender, "@"), "@") {
		return rule, errors.New("The address is not valid")
	}
	return rule, nil
}

func (a *App) checkAction(action string) error {
	if days, isTimed := waits(action); isTimed {
		if days > maxDays {
			return errors.New("Use 1 to 3650 days")
		}
		return nil
	}
	if group, sorts := strings.CutPrefix(action, toGroup); sorts {
		return a.checkGroup(group)
	}
	if action != store.DoKeep && action != store.DoSpam {
		return errors.New("Unknown action")
	}
	return nil
}

func (a *App) checkNotMine(sender string) error {
	accounts, err := a.st.Accounts()
	if err == nil && slices.ContainsFunc(addresses(accounts), func(address string) bool { return strings.EqualFold(address, sender) }) {
		return errors.New("This is your own address")
	}
	return err
}

func (a *App) PreviewEdit(edit RuleEdit) (*EditView, error) {
	rule, err := a.edited(edit)
	if err != nil {
		return nil, err
	}
	if rule.ID == 0 {
		rule.ID = draftID
	}
	rows, accounts, _, err := a.rowsWith(&rule)
	if err != nil {
		return nil, err
	}
	policy, err := a.st.Policy()
	if err != nil {
		return nil, err
	}
	view := &EditView{Pattern: rule.Pattern}
	for _, account := range accounts {
		jobs, err := a.ruleJobs(account, rows, rule.ID)
		if err != nil {
			return nil, err
		}
		for _, list := range jobs {
			for _, job := range list {
				for _, msg := range job.msgs {
					if movable(msg, policy.KeepStarred()) {
						view.Count++
					}
				}
			}
		}
	}
	return view, nil
}

// EditRule saves the change and runs the rule. Mails that it moved before stay there.
func (a *App) EditRule(edit RuleEdit) (*Result, error) {
	defer a.begin()()
	rule, err := a.edited(edit)
	if err != nil {
		return nil, err
	}
	return a.saveRule(rule)
}

func (a *App) saveRule(rule store.Rule) (*Result, error) {
	if rule.ID == 0 {
		msgs, msgsErr := a.st.Messages(store.Inbox)
		policy, policyErr := a.st.Policy()
		if err := errors.Join(msgsErr, policyErr); err != nil {
			return nil, err
		}
		if err := a.automate(rule.Sender, msgs, policy); err != nil {
			return nil, err
		}
	}
	if err := a.st.SetRule(rule); err != nil {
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
	i := slices.IndexFunc(rules, func(old store.Rule) bool {
		return old.Account == rule.Account && old.Sender == rule.Sender && old.Pattern == rule.Pattern
	})
	if i < 0 {
		return res, nil // a broader rule already does this
	}
	rule.ID = rules[i].ID
	for _, account := range accounts {
		if err := a.runRules(res, account, rows, rule.ID); err != nil {
			res.Errors = append(res.Errors, ErrLater.Error(), account.Name+": "+err.Error())
		}
	}
	return res, nil
}

// machine treats a sender as automated, because patterns only work on such mail.
func machine(sender string, msgs []*classify.Msg, policy classify.Policy) (classify.Policy, []store.Mark) {
	policy = maps.Clone(policy)
	if builtin := policy[classify.NamePeople]; slices.Contains(builtin.Also, sender) {
		builtin.Also = slices.DeleteFunc(slices.Clone(builtin.Also), func(entry string) bool { return entry == sender })
		policy[classify.NamePeople] = builtin
	}
	var marks []store.Mark
	for _, msg := range msgs {
		if msg.FromAddr == sender && policy.Person(msg, false) {
			marks = append(marks, store.Mark{Kind: msg.Kind, Sender: sender, Mark: store.MarkAutomated})
		}
	}
	return policy, marks
}

func (a *App) automate(sender string, msgs []*classify.Msg, old classify.Policy) error {
	policy, marks := machine(sender, msgs, old)
	if len(policy[classify.NamePeople].Also) != len(old[classify.NamePeople].Also) {
		if err := a.st.SetBuiltin(classify.NamePeople, policy[classify.NamePeople]); err != nil {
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
func (a *App) SwapRule(swap Swap) (*Result, error) {
	defer a.begin()()
	var save func() (*Result, error)
	switch {
	case swap.Rule != nil:
		swap.Rule.ID = 0
		rule, err := a.edited(*swap.Rule)
		if err != nil {
			return nil, err
		}
		save = func() (*Result, error) { return a.saveRule(rule) }
	case swap.Sweep != nil:
		swap.Sweep.ID = 0
		sweep, err := a.checkSweep(*swap.Sweep)
		if err != nil {
			return nil, err
		}
		save = func() (*Result, error) { return a.makeSweep(sweep) }
	case swap.Word != "":
		if swap.Group != classify.NameSuspicious {
			if err := a.checkGroup(swap.Group); err != nil {
				return nil, err
			}
		}
		policy, err := a.st.Policy()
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
		save = func() (*Result, error) { return &Result{Errors: []string{}}, a.st.SetBuiltin(swap.Group, builtin) }
	default:
		return nil, errors.New("Unknown rule")
	}
	if err := a.dropRule(swap.Old); err != nil {
		return nil, err
	}
	return save()
}

func (a *App) dropRule(key string) error {
	rules, rulesErr := a.st.Rules()
	sweeps, sweepsErr := a.st.Sweeps()
	if err := errors.Join(rulesErr, sweepsErr); err != nil {
		return err
	}
	for _, rule := range rules {
		if fmt.Sprint("r", rule.ID) == key {
			return a.st.DeleteRule(rule.ID)
		}
	}
	for _, sweep := range sweeps {
		if fmt.Sprint("s", sweep.ID) == key {
			return a.st.DeleteSweep(sweep.ID)
		}
	}
	return ErrStale
}
