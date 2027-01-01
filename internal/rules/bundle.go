package rules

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
	"github.com/403-html/sheaf/internal/groups"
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

const (
	bundleVersion = 1
	maxAddress    = 320  // the longest mail address
	maxText       = 2000 // the longest pattern or setting
	maxTitle      = 30   // letters in the name of a group
)

// bundled are the settings that make sense on another computer.
var bundled = []string{"sorts", "lang", "look", "order", "details", "kinds"}

func accountMark(account store.Account) string {
	hash := sha256.Sum256([]byte(strings.ToLower(account.Host + "\n" + account.Username)))
	return hex.EncodeToString(hash[:8])
}

func (r *Rules) Export() ([]byte, error) {
	r.Working.Lock()
	defer r.Working.Unlock()
	accounts, accountsErr := r.Store.Accounts()
	prefs, prefsErr := r.Store.Prefs()
	policy, policyErr := r.Store.Policy()
	rules, rulesErr := r.Store.Rules()
	sweeps, sweepsErr := r.Store.Sweeps()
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

func (r *Rules) Import(request Import) (*ImportView, error) {
	defer r.Begin()()
	var bundle Bundle
	if json.Unmarshal([]byte(request.File), &bundle) != nil || bundle.Sheaf < 1 {
		return nil, errNotSheaf
	}
	if bundle.Sheaf > bundleVersion {
		return nil, errors.New("This file needs a newer version of Sheaf")
	}
	view, todo, err := r.plan(request, bundle)
	if err != nil || !request.Do {
		return view, err
	}
	for _, step := range todo {
		if err := step(); err != nil {
			return nil, err
		}
	}
	return view, r.TidyRules()
}

// known is what this computer has before the import.
type known struct {
	accounts []store.Account
	prefs    map[string]string
	policy   classify.Policy
	rules    []store.Rule
	sweeps   []store.Sweep
	msgs     []*classify.Msg
}

func (r *Rules) known() (now known, err error) {
	var accountsErr, prefsErr, policyErr, rulesErr, sweepsErr, msgsErr error
	now.accounts, accountsErr = r.Store.Accounts()
	now.prefs, prefsErr = r.Store.Prefs()
	now.policy, policyErr = r.Store.Policy()
	now.rules, rulesErr = r.Store.Rules()
	now.sweeps, sweepsErr = r.Store.Sweeps()
	now.msgs, msgsErr = r.Store.Messages(store.Inbox)
	return now, errors.Join(accountsErr, prefsErr, policyErr, rulesErr, sweepsErr, msgsErr)
}

// planner collects the steps of an import, and what they change.
type planner struct {
	app   *Rules
	now   known
	view  *ImportView
	steps []func() error
	names map[string]string // the name here for each group of the file
	ids   map[string]int64  // the account here for each mark of the file
	last  int               // the highest number of an own group
}

func (p *planner) do(step func() error) { p.steps = append(p.steps, step) }

// plan checks the whole file before the first change. The file can come from anybody.
func (r *Rules) plan(request Import, bundle Bundle) (*ImportView, []func() error, error) {
	now, err := r.known()
	if err != nil {
		return nil, nil, err
	}
	work := &planner{app: r, now: now, view: &ImportView{Groups: []string{}, Safe: []string{}}, steps: []func() error{}, names: map[string]string{}, last: lastOwn(now.policy), ids: map[string]int64{"": 0}}
	for _, account := range now.accounts {
		work.ids[accountMark(account)] = account.ID
	}
	if err := work.groups(request.Groups, bundle); err != nil {
		return nil, nil, err
	}
	if request.Settings {
		work.settings(bundle)
	}
	if request.Rules {
		for _, rule := range bundle.Rules {
			work.rule(rule)
		}
		for _, sweep := range bundle.Deletes {
			work.sweep(sweep)
		}
	}
	return work.view, work.steps, nil
}

func (p *planner) settings(bundle Bundle) {
	for _, name := range bundled {
		text := ownWord.ReplaceAllStringFunc(bundle.Settings[name], func(number string) string { return cmp.Or(p.names[number], "none") })
		if text != "" && text != p.now.prefs[name] && goodPref(name, text) {
			p.view.Settings++
			p.do(func() error { return p.app.Store.SetPref(name, text) })
		}
	}
}

func (p *planner) rule(rule BundleRule) {
	id, isHere := p.ids[rule.Only]
	wanted := store.Rule{Account: id, Sender: strings.ToLower(strings.TrimSpace(rule.Sender)), Pattern: strings.Join(strings.Fields(rule.Pattern), " "), Action: rule.Action}
	if group, ok := strings.CutPrefix(wanted.Action, groups.ToGroup); ok {
		wanted.Action = groups.ToGroup + p.names[group]
	}
	if !isHere || !goodRule(wanted, groups.Addresses(p.now.accounts)) {
		p.view.Skipped++
		return
	}
	i := slices.IndexFunc(p.now.rules, func(old store.Rule) bool {
		return old.Sender == wanted.Sender && old.Pattern == wanted.Pattern && (old.Account == wanted.Account || old.Account == 0)
	})
	switch {
	case i < 0:
		p.view.Rules++
	case p.now.rules[i].Action == wanted.Action:
		return
	default:
		p.view.Other++
		wanted.ID, wanted.Account = p.now.rules[i].ID, p.now.rules[i].Account
	}
	if wanted.Action == store.DoSpam {
		p.view.Spam++
	}
	p.now.rules = append(p.now.rules, wanted)
	p.do(func() error {
		policy, err := p.app.Store.Policy() // the groups of the file are saved by now
		if err != nil {
			return err
		}
		return errors.Join(p.app.automate(wanted.Sender, p.now.msgs, policy), p.app.Store.SetRule(wanted))
	})
}

func (p *planner) sweep(sweep BundleSweep) {
	id, isHere := p.ids[sweep.Only]
	sender := sweep.Value
	if sweep.Field == byDomain {
		sender = "x@" + sweep.Value
	}
	wanted, err := SweepDraft{Field: sweep.Field, Sender: sender, Name: sweep.Value, Pattern: sweep.Pattern, Account: id}.sweep()
	if !isHere || err != nil || len(wanted.Value) > maxAddress || len(wanted.Pattern) > maxText {
		p.view.Skipped++
		return
	}
	if slices.ContainsFunc(p.now.sweeps, func(old store.Sweep) bool {
		return old.Field == wanted.Field && old.Value == wanted.Value && old.Pattern == wanted.Pattern && (old.Account == wanted.Account || old.Account == 0)
	}) {
		return
	}
	p.now.sweeps = append(p.now.sweeps, wanted)
	p.view.Rules++
	p.view.Spam++
	p.do(func() error { return p.app.Store.AddSweep(wanted) })
}

// groups finds the name here for each group of the file, and adds what is new if the user wants it.
func (p *planner) groups(add bool, bundle Bundle) error {
	for _, name := range p.now.policy.Names() {
		if !classify.IsOwn(name) {
			p.names[name] = name
		}
	}
	for _, name := range classify.Policy(bundle.Groups).Names() {
		group, found := bundle.Groups[name]
		if !found {
			continue
		}
		group.Title = strings.Join(strings.Fields(group.Title), " ")
		if !goodGroup(name, group) {
			return errNotSheaf
		}
		to, isNew, err := p.nameHere(name, group.Title, add)
		if err != nil {
			return err
		}
		if to == "" {
			continue // its rules are skipped too
		}
		p.names[name] = to
		if !add {
			continue
		}
		if err := p.group(to, isNew, group); err != nil {
			return err
		}
	}
	return nil
}

func goodGroup(name string, group classify.Builtin) bool {
	if utf8.RuneCountInString(group.Title) > maxTitle || strings.ContainsFunc(group.Title, func(char rune) bool { return char < ' ' }) {
		return false
	}
	return (group.Icon == "" || iconName.MatchString(group.Icon)) && !(classify.IsOwn(name) && group.Title == "")
}

// titled finds another group with this title.
func (p *planner) titled(title, but string) string {
	for _, name := range p.now.policy.Names() {
		if name != but && strings.EqualFold(p.now.policy[name].Title, title) {
			return name
		}
	}
	return ""
}

// nameHere gives a new number to an own group. One with the same title is the same group.
func (p *planner) nameHere(name, title string, add bool) (to string, isNew bool, err error) {
	if !classify.IsOwn(name) {
		return name, false, nil
	}
	if to = p.titled(title, ""); to != "" || !add {
		return to, false, nil
	}
	if len(p.now.policy.Names())-len(classify.Builtins) >= maxGroups {
		return "", false, errors.New("There are too many groups")
	}
	p.last++
	return "own" + strconv.Itoa(p.last), true, nil
}

// group adds the entries of the file to a group. It never takes one away.
func (p *planner) group(name string, isNew bool, group classify.Builtin) error {
	old := p.now.policy[name]
	fresh := classify.Builtin{Off: group.Off, Auto: group.Auto, Title: old.Title, Icon: old.Icon, Also: union(old.Also, group.Also), Except: union(old.Except, group.Except)}
	if classify.Named(name) {
		fresh.Icon = cmp.Or(group.Icon, old.Icon)
		if group.Title != "" && p.titled(group.Title, name) == "" {
			fresh.Title = group.Title
		}
	}
	if err := fresh.Check(name); err != nil {
		return err
	}
	if name == classify.NameSuspicious {
		for _, entry := range fresh.Except {
			if !slices.Contains(old.Except, entry) {
				p.view.Safe = append(p.view.Safe, entry)
			}
		}
	}
	switch {
	case isNew:
		p.view.Groups = append(p.view.Groups, fresh.Title)
	case sameGroup(fresh, old):
		return nil
	default:
		p.view.Changed++
	}
	p.now.policy[name] = fresh
	p.do(func() error { return p.app.Store.SetBuiltin(name, fresh) })
	return nil
}

func sameGroup(first, second classify.Builtin) bool {
	return first.Off == second.Off && first.Auto == second.Auto && first.Title == second.Title && first.Icon == second.Icon &&
		slices.Equal(first.Also, union(second.Also, nil)) && slices.Equal(first.Except, union(second.Except, nil))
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
	if len(value) > maxText || !utf8.ValidString(value) {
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
	isAddress := strings.Contains(strings.Trim(rule.Sender, "@"), "@") && !strings.ContainsFunc(rule.Sender, func(char rune) bool { return char <= ' ' })
	if !isAddress || len(rule.Sender) > maxAddress || len(rule.Pattern) > maxText {
		return false
	}
	if rule.Pattern != pattern.Others && pattern.Valid(strings.Fields(rule.Pattern)) != nil {
		return false
	}
	isMine := slices.ContainsFunc(own, func(address string) bool { return strings.EqualFold(address, rule.Sender) })
	return !(groups.Bans(rule) && isMine) && goodAction(rule)
}

func goodAction(rule store.Rule) bool {
	if rule.Action == store.DoKeep || rule.Action == store.DoSpam {
		return true
	}
	if days, isTimed := waits(rule.Action); isTimed && days <= maxDays {
		return true
	}
	group, sorts := strings.CutPrefix(rule.Action, groups.ToGroup)
	return sorts && rule.Account == 0 && group != "" && group != classify.NameStarred && group != classify.NameSuspicious
}
