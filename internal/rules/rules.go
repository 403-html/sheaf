package rules

import (
	"errors"
	"slices"
	"strings"

	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/store"
)

// TidyRules removes rules that a broader rule with the same action covers.
func (r *Rules) TidyRules() error {
	rules, err := r.Store.Rules()
	if err != nil {
		return err
	}
	gone := map[int64]bool{}
	for _, rule := range rules {
		for _, other := range rules {
			if other.ID != rule.ID && !gone[other.ID] && other.Sender == rule.Sender && other.Action == rule.Action && (other.Account == rule.Account || other.Account == 0) &&
				pattern.Covers(strings.Fields(other.Pattern), strings.Fields(rule.Pattern)) {
				gone[rule.ID] = true
				if err := r.Store.DeleteRule(rule.ID); err != nil {
					return err
				}
				break
			}
		}
	}
	return nil
}

func (r *Rules) DeleteRule(id int64) error {
	defer r.Begin()()
	return r.Store.DeleteRule(id)
}

// WidenRule turns a rule for one account into a rule for all accounts.
func (r *Rules) WidenRule(id int64) error {
	defer r.Begin()()
	rules, err := r.Store.Rules()
	if err != nil {
		return err
	}
	for _, rule := range rules {
		if rule.ID == id {
			rule.Account = 0
			return r.Store.SetRule(rule)
		}
	}
	return core.ErrStale
}

func (r *Rules) DeleteMark(mark store.Mark) error {
	defer r.Begin()()
	return r.Store.RemoveMark(mark.Kind, mark.Sender, mark.Mark)
}

// Forget names one decision of the user to remove. Only one field is set.
type Forget struct {
	Rule  int64       `json:"rule"`
	Sweep int64       `json:"sweep"`
	Mark  *store.Mark `json:"mark"`
	Left  *struct{ Kind, Sender string }
	Word  *struct {
		Name, Word string
		Except     bool
	}
}

func (r *Rules) ForgetStep(forget Forget) error {
	switch {
	case forget.Rule != 0:
		return r.Store.DeleteRule(forget.Rule)
	case forget.Sweep != 0:
		return r.Store.DeleteSweep(forget.Sweep)
	case forget.Mark != nil:
		return r.Store.RemoveMark(forget.Mark.Kind, forget.Mark.Sender, forget.Mark.Mark)
	case forget.Left != nil:
		return r.Store.RemoveUnsub(forget.Left.Kind, forget.Left.Sender)
	case forget.Word != nil:
		policy, err := r.Store.Policy()
		if err != nil {
			return err
		}
		if !policy.Has(forget.Word.Name) {
			return errors.New("Unknown rule") // removed on another page
		}
		builtin := policy[forget.Word.Name]
		list := &builtin.Also
		if forget.Word.Except {
			list = &builtin.Except
		}
		*list = slices.DeleteFunc(slices.Clone(*list), func(word string) bool { return word == forget.Word.Word })
		return r.Store.SetBuiltin(forget.Word.Name, builtin)
	}
	return errors.New("Unknown action")
}
