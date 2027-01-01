package rules

import (
	"errors"

	"github.com/403-html/sheaf/internal/classify"
)

// BuiltinRule is one built-in rule for the page.
type BuiltinRule struct {
	Name    string         `json:"name"`
	Default bool           `json:"default"`
	Terms   classify.Terms `json:"terms"`
	classify.Builtin
}

func Builtins(policy classify.Policy) []BuiltinRule {
	out := []BuiltinRule{}
	for _, name := range policy.Names() {
		builtin := policy[name]
		rule := BuiltinRule{name, builtin.IsDefault(), classify.AllTerms()[name], builtin}
		if rule.Also == nil {
			rule.Also = []string{}
		}
		if rule.Except == nil {
			rule.Except = []string{}
		}
		out = append(out, rule)
	}
	return out
}

func (r *Rules) SetBuiltin(name string, builtin classify.Builtin) error {
	defer r.Begin()()
	policy, err := r.Store.Policy()
	if err != nil {
		return err
	}
	if !policy.Has(name) {
		return errors.New("Unknown rule") // removed on another page
	}
	if err := builtin.Check(name); err != nil {
		return err
	}
	builtin.Title, builtin.Icon = policy[name].Title, policy[name].Icon
	return r.Store.SetBuiltin(name, builtin)
}

// ResetBuiltin returns one rule to the default, or all rules for "".
func (r *Rules) ResetBuiltin(name string) error {
	defer r.Begin()()
	if classify.IsOwn(name) {
		return errors.New("Unknown rule") // it has no default
	}
	return r.Store.ResetBuiltin(name)
}
