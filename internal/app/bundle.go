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

// Only is a mark of the account that a rule belongs to. It does not show the address.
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

func accountMark(ac store.Account) string {
	h := sha256.Sum256([]byte(strings.ToLower(ac.Host + "\n" + ac.Username)))
	return hex.EncodeToString(h[:8])
}

func (a *App) Export() ([]byte, error) {
	a.op.Lock()
	defer a.op.Unlock()
	accounts, e1 := a.st.Accounts()
	prefs, e2 := a.st.Prefs()
	policy, e3 := a.st.Policy()
	rules, e4 := a.st.Rules()
	sweeps, e5 := a.st.Sweeps()
	if err := errors.Join(e1, e2, e3, e4, e5); err != nil {
		return nil, err
	}
	marks := map[int64]string{}
	for _, ac := range accounts {
		marks[ac.ID] = accountMark(ac)
	}
	b := Bundle{Sheaf: bundleVersion, Settings: map[string]string{}, Groups: map[string]classify.Builtin(policy), Rules: []BundleRule{}, Deletes: []BundleSweep{}}
	for _, name := range bundled {
		if v := prefs[name]; v != "" {
			b.Settings[name] = v
		}
	}
	for _, r := range rules {
		if r.Account == 0 || marks[r.Account] != "" {
			b.Rules = append(b.Rules, BundleRule{r.Sender, r.Pattern, r.Action, marks[r.Account]})
		}
	}
	for _, w := range sweeps {
		if w.Account == 0 || marks[w.Account] != "" {
			b.Deletes = append(b.Deletes, BundleSweep{w.Field, w.Value, w.Pattern, marks[w.Account]})
		}
	}
	return json.MarshalIndent(b, "", " ")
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

func (a *App) Import(q Import) (*ImportView, error) {
	defer a.begin()()
	var b Bundle
	if json.Unmarshal([]byte(q.File), &b) != nil || b.Sheaf < 1 {
		return nil, errNotSheaf
	}
	if b.Sheaf > bundleVersion {
		return nil, errors.New("This file needs a newer version of Sheaf")
	}
	v, todo, err := a.plan(q, b)
	if err != nil || !q.Do {
		return v, err
	}
	for _, f := range todo {
		if err := f(); err != nil {
			return nil, err
		}
	}
	return v, a.tidyRules()
}

// plan checks the whole file before the first change. The file can come from anybody.
func (a *App) plan(q Import, b Bundle) (*ImportView, []func() error, error) {
	accounts, e1 := a.st.Accounts()
	prefs, e2 := a.st.Prefs()
	policy, e3 := a.st.Policy()
	rules, e4 := a.st.Rules()
	sweeps, e5 := a.st.Sweeps()
	msgs, e6 := a.st.Messages(store.Inbox)
	if err := errors.Join(e1, e2, e3, e4, e5, e6); err != nil {
		return nil, nil, err
	}
	v, todo := &ImportView{Groups: []string{}, Safe: []string{}}, []func() error{}
	names, err := a.planGroups(q.Groups, b, policy, v, &todo)
	if err != nil {
		return nil, nil, err
	}
	if q.Settings {
		for _, name := range bundled {
			text := ownWord.ReplaceAllStringFunc(b.Settings[name], func(n string) string { return cmp.Or(names[n], "none") })
			if text != "" && text != prefs[name] && goodPref(name, text) {
				v.Settings++
				todo = append(todo, func() error { return a.st.SetPref(name, text) })
			}
		}
	}
	if !q.Rules {
		return v, todo, nil
	}
	ids, own := map[string]int64{"": 0}, addresses(accounts)
	for _, ac := range accounts {
		ids[accountMark(ac)] = ac.ID
	}
	for _, r := range b.Rules {
		id, here := ids[r.Only]
		n := store.Rule{Account: id, Sender: strings.ToLower(strings.TrimSpace(r.Sender)), Pattern: strings.Join(strings.Fields(r.Pattern), " "), Action: r.Action}
		if g, ok := strings.CutPrefix(n.Action, toGroup); ok {
			n.Action = toGroup + names[g]
		}
		if !here || !goodRule(n, own) {
			v.Skipped++
			continue
		}
		i := slices.IndexFunc(rules, func(o store.Rule) bool {
			return o.Sender == n.Sender && o.Pattern == n.Pattern && (o.Account == n.Account || o.Account == 0)
		})
		if i >= 0 && rules[i].Action == n.Action {
			continue
		}
		if i >= 0 {
			v.Other++
			n.ID, n.Account = rules[i].ID, rules[i].Account
		} else {
			v.Rules++
		}
		if n.Action == "spam" {
			v.Spam++
		}
		rules = append(rules, n)
		todo = append(todo, func() error {
			now, err := a.st.Policy() // the groups of the file are saved by now
			if err != nil {
				return err
			}
			return errors.Join(a.automate(n.Sender, msgs, now), a.st.SetRule(n))
		})
	}
	for _, d := range b.Deletes {
		id, here := ids[d.Only]
		sender := d.Value
		if d.Field == "domain" {
			sender = "x@" + d.Value
		}
		w, err := SweepDraft{Field: d.Field, Sender: sender, Name: d.Value, Pattern: d.Pattern, Account: id}.sweep()
		if !here || err != nil || len(w.Value) > 320 || len(w.Pattern) > 2000 {
			v.Skipped++
			continue
		}
		if slices.ContainsFunc(sweeps, func(o store.Sweep) bool {
			return o.Field == w.Field && o.Value == w.Value && o.Pattern == w.Pattern && (o.Account == w.Account || o.Account == 0)
		}) {
			continue
		}
		sweeps = append(sweeps, w)
		v.Rules++
		v.Spam++
		todo = append(todo, func() error { return a.st.AddSweep(w) })
	}
	return v, todo, nil
}

// planGroups returns the name here for each group of the file. An own group with the same title is the same group.
func (a *App) planGroups(add bool, b Bundle, policy classify.Policy, v *ImportView, todo *[]func() error) (map[string]string, error) {
	names, last := map[string]string{}, 0
	for _, n := range policy.Names() {
		if classify.IsOwn(n) {
			i, _ := strconv.Atoi(n[3:])
			last = max(last, i)
		} else {
			names[n] = n
		}
	}
	titled := func(title, but string) string {
		for _, n := range policy.Names() {
			if n != but && strings.EqualFold(policy[n].Title, title) {
				return n
			}
		}
		return ""
	}
	for _, name := range (classify.Policy(b.Groups)).Names() {
		g, found := b.Groups[name]
		if !found {
			continue
		}
		g.Title = strings.Join(strings.Fields(g.Title), " ")
		if utf8.RuneCountInString(g.Title) > 30 || strings.ContainsFunc(g.Title, func(r rune) bool { return r < ' ' }) || g.Icon != "" && !iconName.MatchString(g.Icon) || classify.IsOwn(name) && g.Title == "" {
			return nil, errNotSheaf
		}
		to, isNew := name, false
		if classify.IsOwn(name) {
			if to = titled(g.Title, ""); to == "" {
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
		n := classify.Builtin{Off: g.Off, Auto: g.Auto, Title: old.Title, Icon: cmp.Or(g.Icon, old.Icon), Also: union(old.Also, g.Also), Except: union(old.Except, g.Except)}
		if g.Title != "" && classify.Named(to) && titled(g.Title, to) == "" {
			n.Title = g.Title
		}
		if !classify.Named(to) {
			n.Icon = old.Icon
		}
		if err := n.Check(to); err != nil {
			return nil, err
		}
		if to == "Suspicious" {
			for _, s := range n.Except {
				if !slices.Contains(old.Except, s) {
					v.Safe = append(v.Safe, s)
				}
			}
		}
		if isNew {
			v.Groups = append(v.Groups, n.Title)
		} else if n.Off != old.Off || n.Auto != old.Auto || n.Title != old.Title || n.Icon != old.Icon || !slices.Equal(n.Also, union(old.Also, nil)) || !slices.Equal(n.Except, union(old.Except, nil)) {
			v.Changed++
		} else {
			continue
		}
		policy[to] = n
		*todo = append(*todo, func() error { return a.st.SetBuiltin(to, n) })
	}
	return names, nil
}

func union(a, b []string) []string {
	out := []string{}
	for _, x := range slices.Concat(a, b) {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

func goodPref(name, v string) bool {
	if len(v) > 2000 || !utf8.ValidString(v) {
		return false
	}
	var m map[string]any
	switch name {
	case "lang":
		return langName.MatchString(v)
	case "details", "kinds":
		return v == "0" || v == "1"
	}
	return json.Unmarshal([]byte(v), &m) == nil && m != nil
}

func goodRule(r store.Rule, own []string) bool {
	if !strings.Contains(strings.Trim(r.Sender, "@"), "@") || len(r.Sender) > 320 || len(r.Pattern) > 2000 || strings.ContainsFunc(r.Sender, func(c rune) bool { return c <= ' ' }) {
		return false
	}
	if r.Pattern != pattern.Others && pattern.Valid(strings.Fields(r.Pattern)) != nil {
		return false
	}
	if r.Action == "spam" && r.Pattern == pattern.Rest && slices.ContainsFunc(own, func(x string) bool { return strings.EqualFold(x, r.Sender) }) {
		return false
	}
	days, timed := waits(r.Action)
	g, sorts := strings.CutPrefix(r.Action, toGroup)
	return r.Action == "keep" || r.Action == "spam" || timed && days <= maxDays || sorts && r.Account == 0 && g != "" && g != "Starred" && g != "Suspicious"
}
