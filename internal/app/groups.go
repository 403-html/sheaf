package app

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/403-html/sheaf/internal/classify"
)

// ---- protected groups of the user ----

const maxGroups = 40

var iconName = regexp.MustCompile(`^[a-z0-9-]{2,30}$`)

// GroupEdit is the name and the icon of a protected group. No Name makes a new group.
type GroupEdit struct {
	Name  string
	Title string // empty: the default name of a built-in group
	Icon  string // empty: the default icon
}

// SaveGroup returns the name of the group.
func (a *App) SaveGroup(edit GroupEdit) (string, error) {
	defer a.begin()()
	policy, err := a.st.Policy()
	if err != nil {
		return "", err
	}
	edit.Title = strings.Join(strings.Fields(edit.Title), " ")
	if edit.Name == "" {
		if edit.Name, err = newGroupName(policy); err != nil {
			return "", err
		}
	} else if !classify.Named(edit.Name) || !policy.Has(edit.Name) {
		return "", errors.New("Unknown group")
	}
	if err := edit.check(policy); err != nil {
		return "", err
	}
	builtin := policy[edit.Name]
	builtin.Title, builtin.Icon = edit.Title, edit.Icon
	return edit.Name, a.st.SetBuiltin(edit.Name, builtin)
}

func newGroupName(policy classify.Policy) (string, error) {
	if len(policy.Names())-len(classify.Builtins) >= maxGroups {
		return "", errors.New("There are too many groups")
	}
	return "own" + strconv.Itoa(lastOwn(policy)+1), nil
}

// lastOwn is the highest number of a group that the user made.
func lastOwn(policy classify.Policy) (last int) {
	for name := range policy {
		if classify.IsOwn(name) {
			number, _ := strconv.Atoi(name[3:])
			last = max(last, number)
		}
	}
	return last
}

func (e GroupEdit) check(policy classify.Policy) error {
	switch {
	case e.Title == "" && classify.IsOwn(e.Name):
		return errors.New("Enter a name")
	case utf8.RuneCountInString(e.Title) > maxTitle || strings.ContainsFunc(e.Title, func(char rune) bool { return char < ' ' }):
		return errors.New("Use a name with at most 30 characters")
	case e.Icon != "" && !iconName.MatchString(e.Icon):
		return errors.New("Unknown icon")
	case e.Title != "" && slices.ContainsFunc(policy.Names(), func(name string) bool { return name != e.Name && strings.EqualFold(policy[name].Title, e.Title) }):
		return errors.New("This name is in use")
	}
	return nil
}

// RemoveGroup deletes a group of the user and the rules that lead to it. No mail moves.
func (a *App) RemoveGroup(name string) error {
	defer a.begin()()
	policy, err := a.st.Policy()
	if err != nil {
		return err
	}
	if !classify.IsOwn(name) || !policy.Has(name) {
		return errors.New("Unknown group")
	}
	rules, err := a.st.Rules()
	if err != nil {
		return err
	}
	for _, rule := range rules {
		if rule.Action == toGroup+name {
			if err := a.st.DeleteRule(rule.ID); err != nil {
				return err
			}
		}
	}
	if err := a.st.Disband(name); err != nil {
		return err
	}
	return a.st.ResetBuiltin(name)
}
