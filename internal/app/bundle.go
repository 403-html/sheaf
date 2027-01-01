package app

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/store"
)

// Bundle is a .sheaf file: settings, groups and rules. It has no mail, no accounts and no passwords.
type Bundle struct {
	Sheaf    int                         `json:"sheaf"` // the version of the format
	Settings map[string]string           `json:"settings"`
	Groups   map[string]classify.Builtin `json:"groups"`
	Rules    []BundleRule                `json:"rules"`
	Deletes  []BundleSweep               `json:"deletes"` // rules that empty the spam folder
}

// BundleRule has a mark in Only for the account that it belongs to. It does not show the address.
type BundleRule struct {
	Sender  string `json:"sender"`
	Pattern string `json:"pattern"`
	Action  string `json:"action"`
	Only    string `json:"only,omitempty"`
}

type BundleSweep struct {
	Field   string `json:"field"`
	Value   string `json:"value,omitempty"`
	Pattern string `json:"pattern"`
	Only    string `json:"only,omitempty"`
}

const bundleVersion = 1

// bundled are the settings that make sense on another computer.
var bundled = []string{"sorts", "lang", "look", "order", "details", "kinds"}

func accountMark(account store.Account) string {
	hash := sha256.Sum256([]byte(strings.ToLower(account.Host + "\n" + account.Username)))
	return hex.EncodeToString(hash[:8])
}

func (a *App) Export() ([]byte, error) {
	a.op.Lock()
	defer a.op.Unlock()
	accounts, accountsErr := a.st.Accounts()
	prefs, prefsErr := a.st.Prefs()
	policy, policyErr := a.st.Policy()
	rules, rulesErr := a.st.Rules()
	sweeps, sweepsErr := a.st.Sweeps()
	if err := errors.Join(accountsErr, prefsErr, policyErr, rulesErr, sweepsErr); err != nil {
		return nil, err
	}
	marks := map[int64]string{}
	for _, account := range accounts {
		marks[account.ID] = accountMark(account)
	}
	bundle := Bundle{Sheaf: bundleVersion, Settings: map[string]string{}, Groups: map[string]classify.Builtin(policy), Rules: []BundleRule{}, Deletes: []BundleSweep{}}
	for _, name := range bundled {
		if value := prefs[name]; value != "" {
			bundle.Settings[name] = value
		}
	}
	for _, rule := range rules {
		if rule.Account == 0 || marks[rule.Account] != "" {
			bundle.Rules = append(bundle.Rules, BundleRule{rule.Sender, rule.Pattern, rule.Action, marks[rule.Account]})
		}
	}
	for _, sweep := range sweeps {
		if sweep.Account == 0 || marks[sweep.Account] != "" {
			bundle.Deletes = append(bundle.Deletes, BundleSweep{sweep.Field, sweep.Value, sweep.Pattern, marks[sweep.Account]})
		}
	}
	return json.MarshalIndent(bundle, "", " ")
}

// Import adds a .sheaf file to the present settings. Without Do it only tells what changes.
type Import struct {
	File                    string
	Settings, Groups, Rules bool
	Do                      bool
}

type ImportView struct {
	Settings int      `json:"settings"`
	Groups   []string `json:"groups"`  // names of new groups
	Changed  int      `json:"changed"` // groups that change
	Rules    int      `json:"rules"`   // new rules
	Other    int      `json:"other"`   // rules that get another action
	Spam     int      `json:"spam"`    // new rules that move mail to spam, or delete spam
	Skipped  int      `json:"skipped"` // rules of an account that is not here, or rules that are not valid
	Safe     []string `json:"safe"`    // senders that are never suspicious after the import
}

var (
	errNotSheaf = errors.New("This is not a Sheaf file")
	ownWord     = regexp.MustCompile(`\bown\d{1,6}\b`)
	langName    = regexp.MustCompile(`^[a-z]{2}$`)
)

func (a *App) Import(request Import) (*ImportView, error) {
	defer a.begin()()
	var bundle Bundle
	if json.Unmarshal([]byte(request.File), &bundle) != nil || bundle.Sheaf < 1 {
		return nil, errNotSheaf
	}
	if bundle.Sheaf > bundleVersion {
		return nil, errors.New("This file needs a newer version of Sheaf")
	}
	view, todo, err := a.plan(request, bundle)
	if err != nil || !request.Do {
		return view, err
	}
	for _, step := range todo {
		if err := step(); err != nil {
			return nil, err
		}
	}
	return view, a.tidyRules()
}

// plan checks the whole file before the first change. The file can come from anybody.
func (a *App) plan(request Import, bundle Bundle) (*ImportView, []func() error, error) {
	accounts, accountsErr := a.st.Accounts()
	prefs, prefsErr := a.st.Prefs()
	policy, policyErr := a.st.Policy()
	rules, rulesErr := a.st.Rules()
	sweeps, sweepsErr := a.st.Sweeps()
	msgs, msgsErr := a.st.Messages(store.Inbox)
	if err := errors.Join(accountsErr, prefsErr, policyErr, rulesErr, sweepsErr, msgsErr); err != nil {
		return nil, nil, err
	}
	view, todo := &ImportView{Groups: []string{}, Safe: []string{}}, []func() error{}
	names, err := a.planGroups(request.Groups, bundle, policy, view, &todo)
	if err != nil {
		return nil, nil, err
	}
	if request.Settings {
		for _, name := range bundled {
			text := ownWord.ReplaceAllStringFunc(bundle.Settings[name], func(number string) string { return cmp.Or(names[number], "none") })
			if text != "" && text != prefs[name] && goodPref(name, text) {
				view.Settings++
				todo = append(todo, func() error { return a.st.SetPref(name, text) })
			}
		}
	}
	if !request.Rules {
		return view, todo, nil
	}
	ids, own := map[string]int64{"": 0}, addresses(accounts)
	for _, account := range accounts {
		ids[accountMark(account)] = account.ID
	}
	for _, rule := range bundle.Rules {
		id, here := ids[rule.Only]
		wanted := store.Rule{Account: id, Sender: strings.ToLower(strings.TrimSpace(rule.Sender)), Pattern: strings.Join(strings.Fields(rule.Pattern), " "), Action: rule.Action}
		if group, ok := strings.CutPrefix(wanted.Action, toGroup); ok {
			wanted.Action = toGroup + names[group]
		}
		if !here || !goodRule(wanted, own) {
			view.Skipped++
			continue
		}
		i := slices.IndexFunc(rules, func(known store.Rule) bool {
			return known.Sender == wanted.Sender && known.Pattern == wanted.Pattern && (known.Account == wanted.Account || known.Account == 0)
		})
		if i >= 0 && rules[i].Action == wanted.Action {
			continue
		}
		if i >= 0 {
			view.Other++
			wanted.ID, wanted.Account = rules[i].ID, rules[i].Account
		} else {
			view.Rules++
		}
		if wanted.Action == store.DoSpam {
			view.Spam++
		}
		rules = append(rules, wanted)
		todo = append(todo, func() error {
			now, err := a.st.Policy() // the groups of the file are saved by now
			if err != nil {
				return err
			}
			return errors.Join(a.automate(wanted.Sender, msgs, now), a.st.SetRule(wanted))
		})
	}
	for _, sweep := range bundle.Deletes {
		id, here := ids[sweep.Only]
		sender := sweep.Value
		if sweep.Field == byDomain {
			sender = "x@" + sweep.Value
		}
		wanted, err := SweepDraft{Field: sweep.Field, Sender: sender, Name: sweep.Value, Pattern: sweep.Pattern, Account: id}.sweep()
		if !here || err != nil || len(wanted.Value) > 320 || len(wanted.Pattern) > 2000 {
			view.Skipped++
			continue
		}
		if slices.ContainsFunc(sweeps, func(known store.Sweep) bool {
			return known.Field == wanted.Field && known.Value == wanted.Value && known.Pattern == wanted.Pattern && (known.Account == wanted.Account || known.Account == 0)
		}) {
			continue
		}
		sweeps = append(sweeps, wanted)
		view.Rules++
		view.Spam++
		todo = append(todo, func() error { return a.st.AddSweep(wanted) })
	}
	return view, todo, nil
}

// planGroups returns the name here for each group of the file. An own group with the same title is the same group.
func (a *App) planGroups(add bool, bundle Bundle, policy classify.Policy, view *ImportView, todo *[]func() error) (map[string]string, error) {
	names, last := map[string]string{}, 0
	for _, name := range policy.Names() {
		if classify.IsOwn(name) {
			i, _ := strconv.Atoi(name[3:])
			last = max(last, i)
		} else {
			names[name] = name
		}
	}
	titled := func(title, but string) string {
		for _, name := range policy.Names() {
			if name != but && strings.EqualFold(policy[name].Title, title) {
				return name
			}
		}
		return ""
	}
	for _, name := range (classify.Policy(bundle.Groups)).Names() {
		builtin, found := bundle.Groups[name]
		if !found {
			continue
		}
		builtin.Title = strings.Join(strings.Fields(builtin.Title), " ")
		if utf8.RuneCountInString(builtin.Title) > 30 || strings.ContainsFunc(builtin.Title, func(char rune) bool { return char < ' ' }) || builtin.Icon != "" && !iconName.MatchString(builtin.Icon) || classify.IsOwn(name) && builtin.Title == "" {
			return nil, errNotSheaf
		}
		to, isNew := name, false
		if classify.IsOwn(name) {
			if to = titled(builtin.Title, ""); to == "" {
				if !add {
					continue // its rules are skipped too
				}
				if len(policy.Names())-len(classify.Builtins) >= maxGroups {
					return nil, errors.New("There are too many groups")
				}
				last++
				to, isNew = "own"+strconv.Itoa(last), true
			}
			names[name] = to
		}
		if !add {
			continue
		}
		old := policy[to]
		fresh := classify.Builtin{Off: builtin.Off, Auto: builtin.Auto, Title: old.Title, Icon: cmp.Or(builtin.Icon, old.Icon), Also: union(old.Also, builtin.Also), Except: union(old.Except, builtin.Except)}
		if builtin.Title != "" && classify.Named(to) && titled(builtin.Title, to) == "" {
			fresh.Title = builtin.Title
		}
		if !classify.Named(to) {
			fresh.Icon = old.Icon
		}
		if err := fresh.Check(to); err != nil {
			return nil, err
		}
		if to == classify.NameSuspicious {
			for _, entry := range fresh.Except {
				if !slices.Contains(old.Except, entry) {
					view.Safe = append(view.Safe, entry)
				}
			}
		}
		switch {
		case isNew:
			view.Groups = append(view.Groups, fresh.Title)
		case fresh.Off != old.Off || fresh.Auto != old.Auto || fresh.Title != old.Title || fresh.Icon != old.Icon || !slices.Equal(fresh.Also, union(old.Also, nil)) || !slices.Equal(fresh.Except, union(old.Except, nil)):
			view.Changed++
		default:
			continue
		}
		policy[to] = fresh
		*todo = append(*todo, func() error { return a.st.SetBuiltin(to, fresh) })
	}
	return names, nil
}

func union(first, other []string) []string {
	out := []string{}
	for _, entry := range slices.Concat(first, other) {
		if !slices.Contains(out, entry) {
			out = append(out, entry)
		}
	}
	return out
}

func goodPref(name, value string) bool {
	if len(value) > 2000 || !utf8.ValidString(value) {
		return false
	}
	var values map[string]any
	switch name {
	case "lang":
		return langName.MatchString(value)
	case "details", "kinds":
		return value == "0" || value == "1"
	}
	return json.Unmarshal([]byte(value), &values) == nil && values != nil
}

func goodRule(rule store.Rule, own []string) bool {
	if !strings.Contains(strings.Trim(rule.Sender, "@"), "@") || len(rule.Sender) > 320 || len(rule.Pattern) > 2000 || strings.ContainsFunc(rule.Sender, func(char rune) bool { return char <= ' ' }) {
		return false
	}
	if rule.Pattern != pattern.Others && pattern.Valid(strings.Fields(rule.Pattern)) != nil {
		return false
	}
	if rule.Action == store.DoSpam && rule.Pattern == pattern.Rest && slices.ContainsFunc(own, func(address string) bool { return strings.EqualFold(address, rule.Sender) }) {
		return false
	}
	days, timed := waits(rule.Action)
	group, sorts := strings.CutPrefix(rule.Action, toGroup)
	return rule.Action == store.DoKeep || rule.Action == store.DoSpam || timed && days <= maxDays || sorts && rule.Account == 0 && group != "" && group != classify.NameStarred && group != classify.NameSuspicious
}
