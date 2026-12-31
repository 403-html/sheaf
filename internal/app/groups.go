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
func (a *App) SaveGroup(q GroupEdit) (string, error) {
	defer a.begin()()
	policy, err := a.st.Policy()
	if err != nil {
		return "", err
	}
	q.Title = strings.Join(strings.Fields(q.Title), " ")
	if q.Name == "" {
		n := 0
		for name := range policy {
			if classify.IsOwn(name) {
				i, _ := strconv.Atoi(name[3:])
				n = max(n, i)
			}
		}
		if len(policy.Names())-len(classify.Builtins) >= maxGroups {
			return "", errors.New("There are too many groups")
		}
		q.Name = "own" + strconv.Itoa(n+1)
	} else if !classify.Named(q.Name) || !policy.Has(q.Name) {
		return "", errors.New("Unknown group")
	}
	if q.Title == "" && classify.IsOwn(q.Name) {
		return "", errors.New("Enter a name")
	}
	if utf8.RuneCountInString(q.Title) > 30 || strings.ContainsFunc(q.Title, func(r rune) bool { return r < ' ' }) {
		return "", errors.New("Use a name with at most 30 characters")
	}
	if q.Icon != "" && !iconName.MatchString(q.Icon) {
		return "", errors.New("Unknown icon")
	}
	if q.Title != "" && slices.ContainsFunc(policy.Names(), func(n string) bool { return n != q.Name && strings.EqualFold(policy[n].Title, q.Title) }) {
		return "", errors.New("This name is in use")
	}
	b := policy[q.Name]
	b.Title, b.Icon = q.Title, q.Icon
	return q.Name, a.st.SetBuiltin(q.Name, b)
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
	for _, r := range rules {
		if r.Action == toGroup+name {
			if err := a.st.DeleteRule(r.ID); err != nil {
				return err
			}
		}
	}
	if err := a.st.Disband(name); err != nil {
		return err
	}
	return a.st.ResetBuiltin(name)
}
