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
		number := 0
		for name := range policy {
			if classify.IsOwn(name) {
				i, _ := strconv.Atoi(name[3:])
				number = max(number, i)
			}
		}
		if len(policy.Names())-len(classify.Builtins) >= maxGroups {
			return "", errors.New("There are too many groups")
		}
		edit.Name = "own" + strconv.Itoa(number+1)
	} else if !classify.Named(edit.Name) || !policy.Has(edit.Name) {
		return "", errors.New("Unknown group")
	}
	if edit.Title == "" && classify.IsOwn(edit.Name) {
		return "", errors.New("Enter a name")
	}
	if utf8.RuneCountInString(edit.Title) > 30 || strings.ContainsFunc(edit.Title, func(char rune) bool { return char < ' ' }) {
		return "", errors.New("Use a name with at most 30 characters")
	}
	if edit.Icon != "" && !iconName.MatchString(edit.Icon) {
		return "", errors.New("Unknown icon")
	}
	if edit.Title != "" && slices.ContainsFunc(policy.Names(), func(name string) bool { return name != edit.Name && strings.EqualFold(policy[name].Title, edit.Title) }) {
		return "", errors.New("This name is in use")
	}
	builtin := policy[edit.Name]
	builtin.Title, builtin.Icon = edit.Title, edit.Icon
	return edit.Name, a.st.SetBuiltin(edit.Name, builtin)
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
