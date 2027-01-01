// Package app joins grouping, rules, the undo log and the mail servers.
package app

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/store"
)

const (
	holeMails   = 40 // mails that holes reads
	maxLocks    = 9
	maxLockedBy = 4
	headerStep  = 200 // mails that a scan reads at once
)

const (
	Suspicious = iota + 1
	Protected
	Patterned
	Leftover
	Single
	People
	Spam  // the spam folder of the provider
	Other // any other folder, read live from the server
)

// Secrets keeps passwords outside of the database.
type Secrets interface {
	Get(account string) (string, error)
	Set(account, password string) error
	Delete(account string) error
}

type App struct {
	st       *store.Store
	secrets  Secrets
	out      outbox
	insecure bool // demo and tests only
	op       sync.Mutex
	rev      atomic.Int64
	progress atomic.Value
	reader   reader
	threads  reader // its own connections: a search in a big folder can take minutes
	index    indexCache
	live     live
	scanMu   sync.Mutex
	visitMu  sync.Mutex // the last visits of the groups
	running  *scanRun
	batch    *batch       // only while Batch runs, under op
	queued   atomic.Int64 // steps that the server has but did not do yet
	pool     pool
	watch    watch
	sites    sites
}

func New(storage *store.Store, sec Secrets, insecure bool) *App {
	engine := &App{st: storage, secrets: sec, insecure: insecure}
	engine.progress.Store("")
	engine.rev.Store(1)
	return engine
}

var (
	ErrBusy  = errors.New("Sheaf checks your mail now. Try again in a moment")
	ErrStale = errors.New("The list changed in the meantime. Try again")
	ErrLater = errors.New("The rule is saved. The mails move at the next scan")
)

// begin waits for the running task, then blocks others.
func (a *App) begin() func() {
	a.op.Lock()
	return func() { a.rev.Add(1); a.end() }
}

func (a *App) end() { a.progress.Store(""); a.index.drop(); a.op.Unlock() }

func (a *App) Progress() string                 { return a.progress.Load().(string) }
func (a *App) say(format string, values ...any) { a.progress.Store(fmt.Sprintf(format, values...)) }

// ---- grouping ----

type Decision struct {
	Action string `json:"action"`
	RuleID int64  `json:"ruleId"`
	All    bool   `json:"all"`
}

// Row is one line in the UI: a sender, plus a pattern in group 3.
type Row struct {
	Part
	Key       string             `json:"key"`
	Group     int                `json:"group"`
	Kind      string             `json:"kind"`
	Sender    string             `json:"sender"`
	Real      string             `json:"real,omitempty"` // the sender behind Hide My Email
	Name      string             `json:"name"`
	Pattern   string             `json:"pattern"`
	Holes     []pattern.Hole     `json:"holes"` // the changing places of the pattern
	Reasons   []string           `json:"reasons"`
	Counts    map[int64]int      `json:"counts"`
	Unread    map[int64]int      `json:"unread"`
	Starred   map[int64]int      `json:"starred"`
	Decisions map[int64]Decision `json:"decisions"`
	Good      bool               `json:"good"`           // spam that is maybe not spam
	Because   []string           `json:"because"`        // what made the mails protected
	Ours      bool               `json:"ours,omitempty"` // spam that a rule or a click of the user put there
	Mine      bool               `json:"mine"`           // sent mail that the user keeps in a folder
	Locks     []string           `json:"locks"`          // why: the kinds
	LockedBy  []string           `json:"lockedBy"`       // what made them locked
	Parts     map[int64]*Part    `json:"parts"`          // the same facts for one account
	locked    map[*classify.Msg]bool
	msgs      []*classify.Msg
}

// Part has the facts of a row that differ between accounts.
type Part struct {
	Examples []string `json:"examples"`
	Folder   string   `json:"folder"` // set if all mails are in this one folder
	Latest   int64    `json:"latest"`
	Last     string   `json:"last"`   // subject of the latest mail
	Locked   int      `json:"locked"` // mails of a pattern that no rule moves
}

func (p *Part) add(msg *classify.Msg, first bool) {
	if first {
		p.Folder = msg.Folder
	} else if p.Folder != msg.Folder {
		p.Folder = ""
	}
	if msg.Date >= p.Latest {
		p.Latest, p.Last = msg.Date, msg.Subject
	}
	if len(p.Examples) < 5 && !slices.Contains(p.Examples, msg.Subject) {
		p.Examples = append(p.Examples, msg.Subject)
	}
}

// holes looks at some mails only. That is enough to name the kind.
func holes(pat string, msgs []*classify.Msg) []pattern.Hole {
	var subjects []string
	for _, msg := range msgs[:min(len(msgs), holeMails)] {
		subjects = append(subjects, msg.Subject)
	}
	return pattern.Holes(strings.Fields(pat), subjects)
}

// split takes out the mails with a signal word, such as "invoice" or "failed".
func split(msgs []*classify.Msg) (plain, rest []*classify.Msg) {
	for _, msg := range msgs {
		if pattern.Match(strings.Fields(pattern.Others), pattern.Parse(msg.Subject)) {
			plain = append(plain, msg)
		} else {
			rest = append(rest, msg)
		}
	}
	return plain, rest
}

func news(msgs []*classify.Msg) bool {
	total := 0
	for _, msg := range msgs {
		if msg.ListUnsub {
			total++
		}
	}
	return total*2 >= len(msgs)
}

// bulk reports a sender of mass mail: with an unsubscribe header, or with many plain mails.
func bulk(plain []*classify.Msg, all int) bool {
	return len(plain) >= pattern.MinMessages && news(plain) || len(plain) >= 10 && len(plain)*4 >= all*3
}

func (r *Row) add(msg *classify.Msg) {
	if len(r.msgs) == 0 {
		r.Name, r.Real = msg.FromName, msg.Hidden()
	}
	if r.Parts == nil {
		r.Parts = map[int64]*Part{}
	}
	if r.Parts[msg.Account] == nil {
		r.Parts[msg.Account] = &Part{}
	}
	r.Part.add(msg, len(r.msgs) == 0)
	r.Parts[msg.Account].add(msg, r.Counts[msg.Account] == 0)
	r.msgs = append(r.msgs, msg)
	r.Counts[msg.Account]++
	if !msg.Seen {
		r.Unread[msg.Account]++
	}
	if msg.Flagged {
		r.Starred[msg.Account]++
	}
}

func addresses(accounts []store.Account) (out []string) {
	for _, account := range accounts {
		out = append(out, account.Username, account.FromAddr)
	}
	return
}

// lock marks the mails that rules must not move. "Spam always" for a whole
// sender is a clear choice, so it has no lock.
func (r *Row) lock(policy classify.Policy) {
	if slices.ContainsFunc(r.msgs, func(msg *classify.Msg) bool { return policy.Locked(msg) != "" }) {
		r.locked = map[*classify.Msg]bool{}
	}
	add := func(list *[]string, text string, limit int) {
		if text != "" && len(*list) < limit && !slices.Contains(*list, text) {
			*list = append(*list, text)
		}
	}
	for _, msg := range r.msgs {
		if why := policy.Locked(msg); why != "" {
			r.locked[msg] = true
			r.Locked++
			r.Parts[msg.Account].Locked++
			add(&r.Locks, why, maxLocks)
			add(&r.LockedBy, policy.BecauseLocked(msg), maxLockedBy)
		}
	}
}

// unlock saves that the user decided about this row. Login codes stay locked.
func (a *App) unlock(row *Row) error {
	policy, err := a.st.Policy()
	if err != nil {
		return err
	}
	changed := map[string]bool{}
	for _, msg := range row.msgs {
		for why := policy.Locked(msg); why != "" && why != classify.NameSecurity; why = policy.Locked(msg) {
			builtin := policy[why]
			if slices.Contains(builtin.Except, row.Sender) {
				break
			}
			builtin.Except = append(slices.Clone(builtin.Except), row.Sender)
			policy[why], changed[why] = builtin, true
		}
	}
	for name := range changed {
		if err := a.st.SetBuiltin(name, policy[name]); err != nil {
			return err
		}
	}
	row.locked, row.Locked, row.Locks, row.LockedBy = nil, 0, nil, nil
	row.lock(policy)
	return nil
}

// wide reports a pattern that takes any subject of the sender.
func wide(pat string) bool { return pat == pattern.Rest || pat == pattern.Others }

// bans reports a rule that sends a whole sender to spam.
func bans(rule store.Rule) bool { return rule.Action == store.DoSpam && rule.Pattern == pattern.Rest }

// Build sorts all mails into rows. The first matching group wins.
func Build(msgs []*classify.Msg, rules []store.Rule, marks []store.Mark, accounts []store.Account, policy classify.Policy) []*Row {
	known := classify.NewKnown(msgs, policy, addresses(accounts)...)
	checked, robot := map[string]bool{}, map[string]bool{}
	for _, mark := range marks {
		if mark.Mark == store.MarkChecked {
			checked[mark.Kind+"\n"+mark.Sender+"\n"+mark.Reason] = true
		} else {
			robot[mark.Kind+"\n"+mark.Sender] = true
		}
	}
	// A shop that writes often and never answers is not a person.
	sent, answers, human := map[string]int{}, map[string]bool{}, map[string]bool{}
	for _, msg := range msgs {
		id := msg.Kind + "\n" + msg.FromAddr
		sent[id]++
		answers[id] = answers[id] || classify.Answered(msg)
		human[id] = human[id] || classify.Human(msg)
	}
	rows := map[string]*Row{}
	row := func(group int, kind, sender, pat string) *Row {
		key := fmt.Sprintf("%d|%s|%s|%s", group, kind, sender, pat)
		if rows[key] == nil {
			rows[key] = &Row{Key: key, Group: group, Kind: kind, Sender: sender, Pattern: pat, Reasons: []string{},
				Counts: map[int64]int{}, Unread: map[int64]int{}, Starred: map[int64]int{}, Decisions: map[int64]Decision{}}
		}
		return rows[key]
	}
	reasons := func(target *Row, why ...string) {
		for _, reason := range why {
			if !slices.Contains(target.Reasons, reason) {
				target.Reasons = append(target.Reasons, reason)
			}
		}
	}
	// A pattern that the user moved to a group. This wins over the group of the sender.
	bySender, moved := map[string][]store.Rule{}, map[string][]store.Rule{}
	for _, rule := range rules {
		if group, ok := strings.CutPrefix(rule.Action, toGroup); !ok {
			bySender[rule.Sender] = append(bySender[rule.Sender], rule)
		} else if !policy[group].Off {
			moved[rule.Sender] = append(moved[rule.Sender], rule)
		}
	}
	for _, userRules := range moved {
		sort.SliceStable(userRules, func(i, other int) bool {
			return pattern.Fixed(strings.Fields(userRules[i].Pattern)) > pattern.Fixed(strings.Fields(userRules[other].Pattern))
		})
	}
	placed := func(msg *classify.Msg) bool {
		if len(moved[msg.FromAddr]) == 0 {
			return false
		}
		words := pattern.Parse(msg.Subject)
		for _, rule := range moved[msg.FromAddr] {
			if !pattern.Match(strings.Fields(rule.Pattern), words) {
				continue
			}
			group, name := Protected, strings.TrimPrefix(rule.Action, toGroup)
			if name == classify.NamePeople {
				group = People
			}
			target := row(group, msg.Kind, msg.FromAddr, rule.Pattern)
			target.add(msg)
			if group == Protected {
				reasons(target, name)
			}
			return true
		}
		return false
	}
	// Mail that fits a rule is not from a person, also if it is the only one now.
	ruled := func(msg *classify.Msg) bool {
		return slices.ContainsFunc(bySender[msg.FromAddr], func(rule store.Rule) bool {
			return pattern.Match(strings.Fields(rule.Pattern), pattern.Parse(msg.Subject))
		})
	}
	// "Spam always" for a whole sender takes all its mail, but never security mail or a protected group.
	banned := func(msg *classify.Msg) bool {
		return policy.Locked(msg) != classify.NameSecurity && policy.Protected(msg) == "" && slices.ContainsFunc(bySender[msg.FromAddr], func(rule store.Rule) bool {
			return bans(rule) && (rule.Account == 0 || rule.Account == msg.Account)
		}) && !slices.ContainsFunc(bySender[msg.FromAddr], func(rule store.Rule) bool {
			return !bans(rule) && rule.Pattern != pattern.Others && rule.Pattern != pattern.Rest && pattern.Match(strings.Fields(rule.Pattern), pattern.Parse(msg.Subject))
		})
	}
	own := map[string]bool{}
	for _, address := range addresses(accounts) {
		own[strings.ToLower(address)] = address != ""
	}
	auto := map[string][]*classify.Msg{}
	for _, msg := range msgs {
		if banned(msg) {
			if !placed(msg) {
				target := row(Patterned, "", msg.FromAddr, pattern.Rest)
				target.add(msg)
			}
			continue
		}
		id := msg.Kind + "\n" + msg.FromAddr
		// A check covers only the reasons that the user saw.
		why := slices.DeleteFunc(known.Suspicious(msg), func(reason string) bool { return checked[id+"\n"+reason] })
		if len(why) > 0 {
			target := row(Suspicious, msg.Kind, msg.FromAddr, "")
			target.add(msg)
			reasons(target, why...)
		} else if placed(msg) {
			continue
		} else if own[strings.ToLower(msg.FromAddr)] && (msg.Folder != "" || (msg.AuthPass || msg.Kept) && policy.Protected(msg) == "") {
			// In the inbox, such a mail can be a fake, so without a proof it stays in sight there.
			target := row(People, ownMail, msg.FromAddr, "")
			target.Mine = true
			target.add(msg)
		} else if kind := policy.Protected(msg); kind != "" {
			// One row for each kind: a sign-in to a bank is Security, its payments are not.
			target := row(Protected, msg.Kind, msg.FromAddr, "="+kind)
			target.Pattern = ""
			target.add(msg)
			reasons(target, kind)
			if reason := policy.Because(msg); reason != "" && len(target.Because) < 4 && !slices.Contains(target.Because, reason) {
				target.Because = append(target.Because, reason)
			}
		} else if !policy.Person(msg, robot[id] || !human[id] || ruled(msg) || sent[id] >= pattern.MinMessages && !answers[id] && classify.Service(msg.Sender())) {
			auto[msg.FromAddr] = append(auto[msg.FromAddr], msg)
		} else {
			row(People, msg.Kind, msg.FromAddr, "").add(msg)
		}
	}

	for sender, members := range auto {
		var templates [][]string
		others := false // the user has a rule for the rest
		for _, rule := range bySender[sender] {
			if rule.Pattern == pattern.Others {
				others = true
				continue
			}
			templates = append(templates, strings.Fields(rule.Pattern))
		}
		sort.SliceStable(templates, func(i, other int) bool { return pattern.Fixed(templates[i]) > pattern.Fixed(templates[other]) })
		var rest []*classify.Msg
		var toks [][]string
		put := func(pat string, msg *classify.Msg) {
			target := row(Patterned, "", sender, pat)
			target.add(msg)
		}
	next:
		for _, msg := range members {
			words := pattern.Parse(msg.Subject)
			for _, tpl := range templates {
				if pattern.Match(tpl, words) {
					put(strings.Join(tpl, " "), msg)
					continue next
				}
			}
			rest = append(rest, msg)
			toks = append(toks, words)
		}
		var left []*classify.Msg
		for _, cluster := range pattern.Group(toks) {
			ok := len(cluster.Members) >= pattern.MinMessages && pattern.Fixed(cluster.Template) >= pattern.MinFixed
			sort.Ints(cluster.Members)
			for _, i := range cluster.Members {
				if ok {
					put(strings.Join(cluster.Template, " "), rest[i])
				} else {
					left = append(left, rest[i])
				}
			}
		}
		// Newsletters have a new subject each time. They make one row, not a mix.
		if plain, rest := split(left); others || bulk(plain, len(left)) {
			left = rest
			for _, msg := range plain {
				put(pattern.Others, msg)
			}
		}
		// What is left can still share a text with a changing part of any length.
		if !others {
			var free [][]string
			for _, msg := range left {
				free = append(free, pattern.Parse(msg.Subject))
			}
			taken := map[int]bool{}
			for _, cluster := range pattern.Gaps(free) {
				for _, i := range cluster.Members {
					put(strings.Join(cluster.Template, " "), left[i])
					taken[i] = true
				}
			}
			var still []*classify.Msg
			for i, msg := range left {
				if !taken[i] {
					still = append(still, msg)
				}
			}
			left = still
		}
		group := Leftover
		if len(left) == 1 {
			group = Single
		}
		for _, msg := range left {
			row(group, "", sender, "").add(msg)
		}
	}

	out := make([]*Row, 0, len(rows))
	for _, target := range rows {
		if target.Pattern != "" {
			target.Holes = holes(target.Pattern, target.msgs)
		}
		if target.Group == Patterned {
			target.lock(policy)
			for _, rule := range bySender[target.Sender] {
				if rule.Pattern != target.Pattern {
					continue
				}
				for _, account := range accounts {
					// A rule for one account wins over a rule for all accounts.
					if _, set := target.Decisions[account.ID]; rule.Account == account.ID || rule.Account == 0 && !set {
						target.Decisions[account.ID] = Decision{rule.Action, rule.ID, rule.Account == 0}
					}
				}
			}
		}
		out = append(out, target)
	}
	sort.Slice(out, func(i, other int) bool {
		first, second := out[i], out[other]
		if first.Group != second.Group {
			return first.Group < second.Group
		}
		if len(first.msgs) != len(second.msgs) {
			return len(first.msgs) > len(second.msgs)
		}
		return first.Key < second.Key
	})
	return out
}

// ourSpam reports spam that the user already decided about: Sheaf moved it, or a "Spam always" rule fits.
func ourSpam(rules []store.Rule, sent map[string]bool) func(*classify.Msg) bool {
	bySender := map[string][]store.Rule{}
	for _, rule := range rules {
		if rule.Action == store.DoSpam {
			bySender[rule.Sender] = append(bySender[rule.Sender], rule)
		}
	}
	return func(msg *classify.Msg) bool {
		return msg.MessageID != "" && sent[store.MailKey(msg.Account, msg.MessageID)] || slices.ContainsFunc(bySender[msg.FromAddr], func(rule store.Rule) bool {
			return (rule.Account == 0 || rule.Account == msg.Account) && pattern.Match(strings.Fields(rule.Pattern), pattern.Parse(msg.Subject))
		})
	}
}

// spamRows groups the spam folder by sender. The provider can be wrong, so
// a sender that also writes to the inbox is marked, unless it looks fake.
// Mail that the user or a rule sent there gets its own row.
func spamRows(spam, inbox []*classify.Msg, ours func(*classify.Msg) bool, policy classify.Policy, accounts []store.Account) []*Row {
	known := classify.NewKnown(inbox, policy, addresses(accounts)...)
	friends := map[string]bool{}
	for _, msg := range inbox {
		friends[msg.Kind+"\n"+msg.FromAddr] = true
	}
	rows := map[string]*Row{}
	var out []*Row
	for _, msg := range spam {
		key, own := fmt.Sprintf("%d|%s|%s|", Spam, msg.Kind, msg.FromAddr), ours(msg)
		if own {
			key += "ours"
		}
		row := rows[key]
		if row == nil {
			row = &Row{Key: key, Group: Spam, Kind: msg.Kind, Sender: msg.FromAddr, Reasons: []string{}, Ours: own, Good: !own && friends[msg.Kind+"\n"+msg.FromAddr],
				Counts: map[int64]int{}, Unread: map[int64]int{}, Starred: map[int64]int{}, Decisions: map[int64]Decision{}}
			rows[key] = row
			out = append(out, row)
		}
		row.add(msg)
		for _, why := range known.Suspicious(msg) {
			row.Good = false
			if !slices.Contains(row.Reasons, why) {
				row.Reasons = append(row.Reasons, why)
			}
		}
	}
	for _, row := range out {
		if row.Good {
			row.Reasons = append(row.Reasons, "This sender also writes to your inbox")
		}
	}
	sort.SliceStable(out, func(i, other int) bool { return out[i].Good && !out[other].Good })
	return out
}

// BuiltinRule is one built-in rule for the page.
type BuiltinRule struct {
	Name    string         `json:"name"`
	Default bool           `json:"default"`
	Terms   classify.Terms `json:"terms"`
	classify.Builtin
}

func builtins(policy classify.Policy) []BuiltinRule {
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

func (a *App) SetBuiltin(name string, builtin classify.Builtin) error {
	defer a.begin()()
	policy, err := a.st.Policy()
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
	return a.st.SetBuiltin(name, builtin)
}

// ResetBuiltin returns one rule to the default, or all rules for "".
func (a *App) ResetBuiltin(name string) error {
	defer a.begin()()
	if classify.IsOwn(name) {
		return errors.New("Unknown rule") // it has no default
	}
	return a.st.ResetBuiltin(name)
}

// SetPref saves a choice of the page.
func (a *App) SetPref(name, value string) error {
	if !slices.Contains([]string{"intro", "sorts", "lang", "look", "order", "folders", "details", "kinds", "split", "cut", "place", "file", "recent", "keep", "frame", "update"}, name) && !signPref.MatchString(name) || len(value) > 2000 {
		return errors.New("Unknown setting")
	}
	return a.st.SetPref(name, value)
}

// signPref is the signature of one account.
var signPref = regexp.MustCompile(`^sign:\d+$`)

// Left is a sender that the user unsubscribed from.
type Left struct {
	Kind   string `json:"kind"`
	Sender string `json:"sender"`
	At     int64  `json:"at"`
}

type State struct {
	Rev      int64                `json:"rev"`
	Accounts []store.Account      `json:"accounts"`
	Unsubs   int                  `json:"unsubs"`
	Rows     []*Row               `json:"rows"`
	Rules    []store.Rule         `json:"rules"`
	Marks    []store.Mark         `json:"marks"`
	Sweeps   []store.Sweep        `json:"sweeps"`
	Left     []Left               `json:"left"`
	Builtins []BuiltinRule        `json:"builtins"`
	Prefs    map[string]string    `json:"prefs"`
	Batches  []store.Batch        `json:"batches"`
	LogSize  map[int64]int64      `json:"logSize"` // bytes for each account
	Used     map[string]store.Use `json:"used"`
	Total    int                  `json:"total"`
	// Fresh counts the mails since the last visit, by row and account.
	Fresh map[string]map[int64]int `json:"fresh"`
	// Since is the newest mail of the last visit, for the rows in Fresh.
	Since  map[string]map[int64]int64 `json:"since"`
	Newest int64                      `json:"newest"`
	Sites  Sites                      `json:"sites"`
}

func (a *App) rows() ([]*Row, []store.Account, []store.Rule, error) { return a.rowsWith(nil) }

// rowsWith shows the groups as they are after a change of one rule.
func (a *App) rowsWith(change *store.Rule) ([]*Row, []store.Account, []store.Rule, error) {
	acc, accErr := a.st.Accounts()
	msgs, msgsErr := a.st.Messages(store.Inbox)
	spam, spamErr := a.st.Messages(store.Spam)
	rules, rulesErr := a.st.Rules()
	marks, marksErr := a.st.Marks()
	policy, policyErr := a.st.Policy()
	sent, sentErr := a.st.SentToSpam()
	if err := errors.Join(accErr, msgsErr, rulesErr, marksErr, spamErr, policyErr, sentErr); err != nil {
		return nil, nil, nil, err
	}
	for _, account := range acc {
		moved, err := a.st.MovedTo(account.ID, mailbox.Inbox)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, msg := range msgs {
			msg.Kept = msg.Kept || msg.Account == account.ID && msg.Folder == "" && moved[msg.MessageID]
		}
	}
	if rule := change; rule != nil {
		rules = append(slices.DeleteFunc(rules, func(other store.Rule) bool {
			return other.ID == rule.ID || other.Sender == rule.Sender && other.Pattern == rule.Pattern && (other.Account == rule.Account || rule.Account == 0)
		}), *rule)
		if rule.ID == draftID {
			protection, more := machine(rule.Sender, msgs, policy)
			policy, marks = protection, append(marks, more...)
		}
	}
	return append(Build(msgs, rules, marks, acc, policy), spamRows(spam, msgs, ourSpam(rules, sent), policy, acc)...), acc, rules, nil
}

func (a *App) State() (*State, error) {
	rev := a.rev.Load()
	index, err := a.indexed()
	if err != nil {
		return nil, err
	}
	batches, batchesErr := a.st.Batches()
	marks, marksErr := a.st.Marks()
	unsubs, unsubsErr := a.Unsubscribable()
	policy, policyErr := a.st.Policy()
	prefs, prefsErr := a.st.Prefs()
	sweeps, sweepsErr := a.st.Sweeps()
	gone, goneErr := a.st.Unsubs()
	if err := errors.Join(batchesErr, marksErr, unsubsErr, policyErr, prefsErr, sweepsErr, goneErr); err != nil {
		return nil, err
	}
	fresh, since, err := a.fresh(index.rows, index.accounts)
	if err != nil {
		return nil, err
	}
	delete(prefs, visitsPref)
	left := []Left{}
	for number, messageID := range gone {
		kind, sender, _ := strings.Cut(number, "\n")
		left = append(left, Left{kind, sender, messageID})
	}
	slices.SortFunc(left, func(first, second Left) int { return cmp.Compare(first.Sender+first.Kind, second.Sender+second.Kind) })
	acc := make([]store.Account, len(index.accounts)) // the index is shared, so copy
	for i, account := range index.accounts {
		acc[i] = sending(account)
	}
	return &State{rev, acc, len(unsubs), index.rows, index.rules, marks, sweeps, left, builtins(policy), prefs, batches, index.size, index.used, len(index.items), fresh, since, newest(index.rows), a.SitesInfo()}, nil
}

// ---- accounts ----

func (a *App) open(account store.Account) (*mailbox.Session, error) {
	password, err := a.secrets.Get(secretKey(account))
	if err != nil {
		return nil, fmt.Errorf("cannot read the saved password: %w", err)
	}
	return a.dial(account, password)
}

func (a *App) dial(account store.Account, password string) (*mailbox.Session, error) {
	return mailbox.Open(a.config(account, password))
}

func (a *App) config(account store.Account, password string) mailbox.Config {
	sec := account.Security
	if a.insecure {
		sec = "insecure"
	}
	return mailbox.Config{Host: account.Host, Port: account.Port, Security: sec, Username: account.Username, Password: password}
}

func secretKey(account store.Account) string { return account.Username + "@" + account.Host }

// AddAccount tests the login before it saves anything. The note is set if
// reading works, but sending does not.
func (a *App) AddAccount(account store.Account, password string) (note string, err error) {
	// No lock here: the first scan of a big mailbox can take minutes.
	account.Name, account.Host, account.Username = strings.TrimSpace(account.Name), strings.ToLower(strings.TrimSpace(account.Host)), strings.TrimSpace(account.Username)
	switch {
	case account.Host == "" || account.Username == "" || password == "":
		return "", errors.New("server, user name and password are required")
	case strings.ContainsAny(account.Host, "/: \t") || account.Port < 1 || account.Port > 65535:
		return "", errors.New("the server name or the port is not valid")
	case account.Kind != "work" && account.Kind != "private":
		return "", errors.New("the account type must be work or private")
	case account.Security != mailbox.TLS && account.Security != mailbox.StartTLS || account.SMTPHost != "" && account.SMTPSecurity != mailbox.TLS && account.SMTPSecurity != mailbox.StartTLS:
		return "", errors.New("the connection must use TLS or STARTTLS")
	}
	if account.Name == "" {
		account.Name = account.Username
	}
	have, err := a.st.Accounts()
	if err != nil {
		return "", err
	}
	known := func(user string) bool {
		return slices.ContainsFunc(have, func(existing store.Account) bool { return existing.Host == account.Host && existing.Username == user })
	}
	errKnown := errors.New("this account is already in the list")
	if known(account.Username) {
		return "", errKnown
	}
	if account.Host == "imap.gmail.com" {
		password = strings.ReplaceAll(password, " ", "") // Google shows the app password with spaces
	}
	account.SMTPHost, account.FromAddr = strings.ToLower(strings.TrimSpace(account.SMTPHost)), strings.TrimSpace(account.FromAddr)
	if account.SMTPHost == "" {
		account.SMTPHost, account.SMTPPort, account.SMTPSecurity = guessSMTP(account.Host)
	}
	if account.FromAddr == "" && strings.Contains(account.Username, "@") {
		account.FromAddr = account.Username
	}
	session, err := a.dial(account, password)
	// Some servers want the full address, although their settings say otherwise.
	if errors.Is(err, mailbox.ErrLogin) && !strings.Contains(account.Username, "@") && strings.Contains(account.FromAddr, "@") {
		full := account
		full.Username = account.FromAddr
		if fresh, err2 := a.dial(full, password); err2 == nil {
			session, err, account.Username = fresh, nil, full.Username
		}
	}
	if err != nil {
		return "", err
	}
	defer session.Close()
	if known(account.Username) {
		return "", errKnown
	}
	if err := session.CanMove(); err != nil {
		return "", err
	}
	if err := a.secrets.Set(secretKey(account), password); err != nil {
		return "", fmt.Errorf("cannot save the password: %w", err)
	}
	if err := a.st.AddAccount(&account); err != nil {
		return "", errors.Join(err, a.secrets.Delete(secretKey(account)))
	}
	a.rev.Add(1)
	a.index.drop()
	if err := a.st.SetSending(account); err != nil {
		return "", err
	}
	if err := mailbox.CheckSMTP(a.smtp(account, password)); err != nil {
		note = "Reading works. Sending does not: " + err.Error()
	}
	return note, nil
}

// Close waits for the running task, then closes the connections and the database.
func (a *App) Close() error {
	a.Flush()
	a.unwatch()
	a.op.Lock()
	defer a.op.Unlock()
	a.hangUp()
	a.reader.mu.Lock()
	defer a.reader.mu.Unlock()
	for id, session := range a.reader.open {
		session.Close()
		delete(a.reader.open, id)
	}
	a.threads.mu.Lock()
	defer a.threads.mu.Unlock()
	for id, session := range a.threads.open {
		session.Close()
		delete(a.threads.open, id)
	}
	return a.st.Close()
}

func (a *App) RemoveAccount(id int64) error {
	defer a.begin()()
	account, err := a.account(id)
	if err != nil {
		return err
	}
	a.hangUp()
	a.reader.close(id)
	a.threads.close(id)
	a.live.forget(id)
	a.watch.mu.Lock()
	a.unwatchOne(id)
	a.watch.mu.Unlock()
	if err := a.st.RemoveAccount(id); err != nil {
		return err
	}
	if err := a.secrets.Delete(secretKey(account)); err != nil {
		return fmt.Errorf("the account is removed, but its password is still saved: %w", err)
	}
	return nil
}

func (a *App) account(id int64) (store.Account, error) {
	all, err := a.st.Accounts()
	for _, account := range all {
		if account.ID == id {
			return account, nil
		}
	}
	return store.Account{}, errors.Join(err, errors.New("unknown account"))
}

// ---- scan ----

type Result struct {
	New      int      `json:"new"`
	Archived int      `json:"archived"`
	Deleted  int      `json:"deleted"`
	Spam     int      `json:"spam"`
	Filed    int      `json:"filed"`          // to a folder of the user
	Folders  int      `json:"folders"`        // old folders deleted
	Kept     []string `json:"kept,omitempty"` // folders that the provider does not let go
	Skipped  int      `json:"skipped"`
	Restored int      `json:"restored"`
	Missing  int      `json:"missing"` // undo did not find them
	Held     int      `json:"held"`    // in folders without rules
	Locked   int      `json:"locked"`  // they look protected
	Errors   []string `json:"errors"`
}

// count adds moved mails to the number of their target.
func (r *Result) count(to, count int) {
	switch to {
	case store.ToTrash:
		r.Deleted += count
	case store.ToSpam:
		r.Spam += count
	case store.ToFolder:
		r.Filed += count
	default:
		r.Archived += count
	}
}

// scanRun is a scan in progress. More than one page can wait for it.
type scanRun struct {
	done chan struct{}
	res  *Result
	err  error
}

// Scan starts a scan, or waits for the running one and returns its result.
func (a *App) Scan() (*Result, error) {
	a.scanMu.Lock()
	if run := a.running; run != nil {
		a.scanMu.Unlock()
		<-run.done
		return run.res, run.err
	}
	if !a.op.TryLock() {
		a.scanMu.Unlock()
		return nil, ErrBusy
	}
	latest := &scanRun{done: make(chan struct{}), err: errors.New("The scan stopped")}
	a.running = latest
	a.scanMu.Unlock()
	defer func() {
		a.scanMu.Lock()
		a.running = nil
		a.end()
		a.scanMu.Unlock()
		close(latest.done)
	}()
	go a.freshSites()
	latest.res, latest.err = a.scan()
	return latest.res, latest.err
}

// scan reads new headers from all accounts, then applies approved rules.
func (a *App) scan() (*Result, error) {
	if err := a.tidyRules(); err != nil {
		return nil, err
	}
	accounts, err := a.st.Accounts()
	if err != nil {
		return nil, err
	}
	res := &Result{Errors: []string{}}
	fail := func(account store.Account, err error) {
		msg := ""
		if err != nil {
			msg = err.Error()
			res.Errors = append(res.Errors, account.Name+": "+msg)
		}
		if err := a.st.ScanResult(account.ID, msg); err != nil {
			res.Errors = append(res.Errors, err.Error())
		}
	}
	var good []store.Account
	for _, account := range accounts {
		added, err := a.sync(account)
		res.New += added
		fail(account, err)
		if err == nil {
			good = append(good, account)
		}
	}
	// Folder rules run first, so an archive rule does not take the same mail.
	// Rules run after every account is read, so that all senders are known.
	rows, _, _, err := a.rows()
	if err != nil {
		return res, err
	}
	sweeps, err := a.st.Sweeps()
	if err != nil {
		return res, err
	}
	for _, account := range good {
		err := a.runRules(res, account, rows)
		if err == nil {
			var added int
			added, err = a.sweep(account, rows, sweeps, true)
			res.Deleted += added
		}
		if err == nil {
			err = a.file(account, res)
		}
		if err == nil {
			err = a.saveKept(account)
		}
		if err != nil {
			fail(account, err)
		}
	}
	return res, a.st.Tidy()
}

func (a *App) sync(account store.Account) (int, error) {
	a.say("%s: connecting", account.Name)
	session, release, err := a.lease(account)
	if err != nil {
		return 0, err
	}
	defer release()
	spam, err := session.SpamFolders(account.Spam)
	if err != nil {
		return 0, err
	}
	archive, err := session.FindArchive(account.Archive)
	if err != nil {
		archive = "" // a missing archive must not stop the scan
	}
	filed, err := session.Filed(append(slices.Clone(spam), archive))
	if err != nil {
		return 0, err
	}
	if session.Gmail() {
		names, err := a.labelsOf(account.ID)
		if err != nil {
			return 0, err
		}
		all, err := session.UserFolders(nil)
		if err != nil {
			return 0, err
		}
		filed = slices.DeleteFunc(names, func(name string) bool { return !slices.Contains(all, name) })
	}
	inboxes := append([]string{""}, filed...)
	// Resolves moves that a crash or a lost connection left open.
	open, err := a.st.Unsettled(account.ID)
	if err != nil {
		return 0, err
	}
	for _, src := range open {
		if slices.Contains(inboxes, src) {
			continue
		}
		box, err := session.Folder(src, true)
		if mailbox.Refused(err) {
			box, err = &mailbox.Box{}, nil // the folder is gone, and so are its mails
		}
		if err == nil {
			err = a.st.Settle(account.ID, store.Left{Folder: src, Validity: box.Validity, All: box.All})
		}
		if err != nil {
			return 0, err
		}
	}
	count := 0
	for _, folder := range inboxes {
		box, err := session.Folder(cmp.Or(folder, mailbox.Inbox), true)
		if folder != "" && mailbox.Refused(err) {
			continue // one closed folder must not stop the scan
		}
		if err != nil {
			return count, err
		}
		if err := a.st.Settle(account.ID, store.Left{Folder: folder, Validity: box.Validity, All: box.All}); err != nil {
			return count, err
		}
		month, err := a.fetch(account, session, store.Inbox, folder, box)
		count += month
		if err != nil {
			return count, err
		}
	}
	if err := errors.Join(a.st.DropEmpty(account.ID), a.saveFolders(account, session, spam, filed), a.st.Keep(store.Inbox, account.ID, inboxes), a.st.Keep(store.Spam, account.ID, spam)); err != nil {
		return count, err
	}
	for _, folder := range spam {
		box, err := session.Folder(folder, true)
		if err != nil {
			return count, err
		}
		if _, err = a.fetch(account, session, store.Spam, folder, box); err != nil {
			return count, err
		}
	}
	return count, a.findSpamLinks(account, session)
}

func (a *App) fetch(account store.Account, session *mailbox.Session, table store.Table, folder string, box *mailbox.Box) (int, error) {
	missing, removed, err := a.st.Sync(table, account.ID, store.Seen{Folder: folder, Validity: box.Validity, UIDs: box.UIDs, Flagged: box.Flagged, Read: box.Seen})
	if err != nil {
		return 0, err
	}
	if len(missing)+removed > 0 {
		a.rev.Add(1)
	}
	// The newest mails come first, and the page shows each part at once.
	slices.SortFunc(missing, func(first, second uint32) int { return cmp.Compare(second, first) })
	count := 0
	for chunk := range slices.Chunk(missing, headerStep) {
		a.say("%s: reading %d of %d new mails", account.Name, count, len(missing))
		msgs, err := session.Headers(box, chunk)
		if err != nil {
			return count, err
		}
		for _, msg := range msgs {
			msg.Folder = folder
		}
		if err := a.st.AddMessages(table, account.ID, msgs); err != nil {
			return count, err
		}
		count += len(msgs)
		a.rev.Add(1)
		a.index.drop()
	}
	return count, nil
}

// ruleless lists the folders that no archive rule touches.
func ruleless(account store.Account) map[string]bool {
	out := map[string]bool{}
	for _, name := range strings.Split(account.RulesOff, "\n") {
		if name != "" {
			out[name] = true
		}
	}
	return out
}

type job struct {
	title string
	rule  string // the rule that asks for it, as in store.Used
	msgs  []*classify.Msg
	all   bool // also starred mail, and mail without an id
	moved int  // the result
}

// movable excludes starred mails, and mails that undo could not find again.
func movable(msg *classify.Msg, keepStarred bool) bool {
	return !(msg.Flagged && keepStarred) && msg.MessageID != ""
}

// move takes inbox mails to the archive, trash or spam, and logs them for undo.
func (a *App) move(account store.Account, jobs []job, automatic bool, to int) (int, error) {
	return a.moveTo(account, jobs, automatic, to, "")
}

// moveTo is move, but ToFolder also needs the name of the folder.
func (a *App) moveTo(account store.Account, jobs []job, automatic bool, to int, target string) (int, error) {
	policy, err := a.st.Policy()
	if err != nil {
		return 0, err
	}
	stars := policy.KeepStarred()
	total := 0
	for i := range jobs {
		jobs[i].msgs = slices.DeleteFunc(jobs[i].msgs, func(msg *classify.Msg) bool { return !jobs[i].all && !movable(msg, stars) })
		total += len(jobs[i].msgs)
	}
	if total == 0 {
		return 0, nil
	}
	session, release, err := a.lease(account)
	if err != nil {
		return 0, err
	}
	defer release()
	find, doing := func() (string, error) { return session.ArchiveFolder(account.Archive) }, "archiving"
	switch to {
	case store.ToTrash:
		find, doing = session.TrashFolder, "deleting"
	case store.ToSpam:
		find, doing = func() (string, error) { return session.SpamFolder(account.Spam) }, "moving to spam"
	case store.ToFolder:
		find, doing = func() (string, error) { return target, session.Exists(target) }, "moving"
	}
	folder, err := find()
	if err != nil {
		return 0, err
	}
	a.rev.Add(1)
	defer func() {
		if err := a.st.DropEmpty(account.ID); err != nil {
			log.Print("undo log: ", err) // an empty entry stays, and the mails are safe
		}
	}()
	var sources []string
	for _, job := range jobs {
		for _, msg := range job.msgs {
			if msg.Folder != folder && !slices.Contains(sources, msg.Folder) {
				sources = append(sources, msg.Folder)
			}
		}
	}
	slices.Sort(sources) // the inbox is first
	count, batches := 0, make([]int64, len(jobs))
	for _, src := range sources {
		name := cmp.Or(src, mailbox.Inbox)
		box, err := session.Folder(name, false)
		if err != nil {
			return count, err
		}
		// The folder can change after the scan, so check each mail again.
		type one struct {
			m   *classify.Msg
			job int
		}
		var entries []one
		taken := map[uint32]bool{}
		for i, job := range jobs {
			for _, msg := range job.msgs {
				if msg.Folder == src && msg.UIDValidity == box.Validity && box.All[msg.UID] && !taken[msg.UID] && (job.all || !(stars && box.Flagged[msg.UID])) {
					taken[msg.UID] = true
					entries = append(entries, one{msg, i})
				}
			}
		}
		// Mails of all jobs go to the server together. Each job has its own line in the undo log.
		for chunk := range slices.Chunk(entries, mailbox.Chunk) {
			a.say("%s: %s %d of %d mails", account.Name, doing, count, total)
			var uids []uint32
			part := map[int][]*classify.Msg{}
			for _, entry := range chunk {
				uids = append(uids, entry.m.UID)
				part[entry.job] = append(part[entry.job], entry.m)
			}
			for i, job := range jobs {
				if len(part[i]) == 0 {
					continue
				}
				if batches[i] == 0 {
					if batches[i], err = a.st.NewBatch(account.ID, job.title, job.rule, automatic, to); err != nil {
						return count, err
					}
				}
				if err := a.st.LogPending(batches[i], account.ID, folder, part[i]); err != nil {
					return count, err
				}
			}
			destValid, dest, moveErr := session.Transfer(uids, folder)
			// Ask the server what is left. If this fails, the next scan settles it.
			left, err := session.Folder(name, false)
			if err != nil {
				return count, errors.Join(moveErr, err)
			}
			if err := a.st.Settle(account.ID, store.Left{Folder: src, Validity: left.Validity, All: left.All, DestValidity: destValid, Dest: dest}); err != nil {
				return count, errors.Join(moveErr, err)
			}
			for _, entry := range chunk {
				if !left.All[entry.m.UID] {
					count++
					jobs[entry.job].moved++
				}
			}
			if moveErr != nil {
				return count, moveErr
			}
		}
	}
	return count, nil
}

// ---- decisions ----

type Request struct {
	Rev     int64  `json:"rev"`
	Key     string `json:"key"`
	Account int64  `json:"account"` // 0 means all accounts
	Action  string `json:"action"`
}

// Decide runs one button click. A click on an old list has no effect.
func (a *App) Decide(request Request) (*Result, error) {
	defer a.begin()()
	if request.Rev != a.rev.Load() {
		return nil, ErrStale
	}
	return a.decide(request, -1)
}

// decide refuses a row that has more mails than the user saw. -1 skips this check.
func (a *App) decide(request Request, seen int) (*Result, error) {
	results, errs := a.decideAll([]Step{{Key: request.Key, Account: request.Account, Action: request.Action, Seen: seen}})
	return results[0], errs[0]
}

// Archive only the mails of now, or also all later ones.
const (
	once   = "once"
	always = "always"
)

// target tells where the mails of an action go. Without one, the action moves no mail or brings it back.
func target(action string) (to int, ok bool) {
	switch action {
	case once, always:
		return store.ToArchive, true
	case store.DoTrash:
		return store.ToTrash, true
	case store.DoSpam:
		return store.ToSpam, true
	}
	return 0, false
}

// decideAll does decisions for several rows. All moves must have the same target, so they go together.
func (a *App) decideAll(steps []Step) ([]*Result, []error) {
	out, errs := make([]*Result, len(steps)), make([]error, len(steps))
	rows, accounts, _, err := a.rows()
	if err != nil {
		for i := range errs {
			errs[i] = err
		}
		return out, errs
	}
	jobs, owner := map[int64][]job{}, map[int64][]int{}
	to := 0
	for i, step := range steps {
		row, err := a.decidable(rows, step)
		if err != nil {
			errs[i] = err
			continue
		}
		dest, moves := target(step.Action)
		if !moves {
			out[i], errs[i] = a.mark(row, step)
			continue
		}
		to = dest
		out[i] = &Result{Errors: []string{}}
		if step.Action == always {
			if !wide(row.Pattern) {
				if errs[i] = a.unlock(row); errs[i] != nil {
					continue
				}
			}
			if errs[i] = a.st.SetRule(store.Rule{Account: step.Account, Sender: row.Sender, Pattern: row.Pattern, Action: store.DoArchive}); errs[i] != nil {
				continue
			}
		}
		for id, job := range a.rowJobs(out[i], row, accounts, step.Account, step.Action == always, to) {
			jobs[id], owner[id] = append(jobs[id], job), append(owner[id], i)
		}
	}
	a.moveJobs(accounts, jobs, to, func(account int64, index int) *Result { return out[owner[account][index]] })
	return out, errs
}

// moveJobs moves the mails of several rows. "of" gives the result of a job.
func (a *App) moveJobs(accounts []store.Account, jobs map[int64][]job, to int, resultOf func(account int64, index int) *Result) {
	for _, account := range accounts {
		list := jobs[account.ID]
		size := make([]int, len(list))
		for index := range list {
			size[index] = len(list[index].msgs)
		}
		_, err := a.move(account, list, false, to)
		for index, job := range list {
			res := resultOf(account.ID, index)
			res.count(to, job.moved)
			res.Skipped += size[index] - job.moved
			if err != nil && job.moved < size[index] {
				res.Errors = append(res.Errors, account.Name+": "+err.Error())
			}
		}
	}
}

// decidable finds the row of a decision, as the user saw it.
func (a *App) decidable(rows []*Row, step Step) (*Row, error) {
	i := slices.IndexFunc(rows, func(row *Row) bool { return row.Key == step.Key })
	if i < 0 {
		return nil, ErrStale
	}
	found, seen := rows[i], step.Seen
	if seen >= 0 {
		for _, msg := range found.msgs {
			if step.Account == 0 || step.Account == msg.Account {
				seen--
			}
		}
		if seen < 0 {
			return nil, ErrStale
		}
	}
	if step.Account != 0 {
		if _, err := a.account(step.Account); err != nil {
			return nil, err
		}
	}
	allowed := map[int][]string{
		Suspicious: {store.MarkChecked, store.DoTrash, store.DoSpam}, Protected: {once}, Patterned: {always, store.DoKeep, once}, Leftover: {once}, Single: {once}, People: {once, store.MarkAutomated}, Spam: {"inbox", store.DoTrash},
	}
	if !slices.Contains(allowed[found.Group], step.Action) {
		return nil, errors.New("this group does not allow that action")
	}
	return found, nil
}

// mark does the decisions that move no mail to another folder of the list.
func (a *App) mark(row *Row, step Step) (*Result, error) {
	res := &Result{Errors: []string{}}
	switch step.Action {
	case store.MarkChecked:
		var marks []store.Mark
		for _, why := range row.Reasons {
			marks = append(marks, store.Mark{Kind: row.Kind, Sender: row.Sender, Mark: store.MarkChecked, Reason: why})
		}
		return res, a.st.AddMarks(marks)
	case store.MarkAutomated:
		return res, a.st.AddMarks([]store.Mark{{Kind: row.Kind, Sender: row.Sender, Mark: store.MarkAutomated}})
	case store.DoKeep:
		return res, a.st.SetRule(store.Rule{Account: step.Account, Sender: row.Sender, Pattern: row.Pattern, Action: store.DoKeep})
	}
	return a.rescue(slices.DeleteFunc(slices.Clone(row.msgs), func(msg *classify.Msg) bool { return step.Account != 0 && msg.Account != step.Account }))
}

// codes finds login codes between other mails, so that one click does not take
// them too. In a row with only codes, the user sees what moves.
func (a *App) codes(row *Row) map[*classify.Msg]bool {
	policy, err := a.st.Policy()
	out := map[*classify.Msg]bool{}
	for _, msg := range row.msgs {
		if err != nil || policy.Locked(msg) == classify.NameSecurity {
			out[msg] = true
		}
	}
	if err == nil && len(out) == len(row.msgs) {
		return nil
	}
	return out
}

// rowJobs lists the mails of one row that can move, for each account. Account 0 means all accounts.
// A rule skips the folders where the user switched the rules off.
func (a *App) rowJobs(res *Result, row *Row, accounts []store.Account, account int64, rule bool, to int) map[int64]job {
	title := row.Sender
	if row.Pattern != "" {
		title += ": " + row.Pattern
	}
	stay := row.locked
	if !rule && to == store.ToArchive {
		stay = a.codes(row)
	} else if to == store.ToSpam && row.Pattern == pattern.Rest {
		stay = nil
	}
	out := map[int64]job{}
	for _, owner := range accounts {
		if account != 0 && account != owner.ID {
			continue
		}
		var held map[string]bool // only rules leave these folders alone
		if rule {
			held = ruleless(owner)
		}
		extra := job{title: title}
		for _, msg := range row.msgs {
			switch {
			case msg.Account != owner.ID:
			case held[msg.Folder]:
				res.Held++
			case stay[msg]:
				res.Locked++
			default:
				extra.msgs = append(extra.msgs, msg)
			}
		}
		if len(extra.msgs) > 0 {
			out[owner.ID] = extra
		}
	}
	return out
}

// tidyRules removes rules that a broader rule with the same action covers.
func (a *App) tidyRules() error {
	rules, err := a.st.Rules()
	if err != nil {
		return err
	}
	gone := map[int64]bool{}
	for _, rule := range rules {
		for _, other := range rules {
			if other.ID != rule.ID && !gone[other.ID] && other.Sender == rule.Sender && other.Action == rule.Action && (other.Account == rule.Account || other.Account == 0) &&
				pattern.Covers(strings.Fields(other.Pattern), strings.Fields(rule.Pattern)) {
				gone[rule.ID] = true
				if err := a.st.DeleteRule(rule.ID); err != nil {
					return err
				}
				break
			}
		}
	}
	return nil
}

func (a *App) DeleteRule(id int64) error {
	defer a.begin()()
	return a.st.DeleteRule(id)
}

// WidenRule turns a rule for one account into a rule for all accounts.
func (a *App) WidenRule(id int64) error {
	defer a.begin()()
	rules, err := a.st.Rules()
	if err != nil {
		return err
	}
	for _, rule := range rules {
		if rule.ID == id {
			rule.Account = 0
			return a.st.SetRule(rule)
		}
	}
	return ErrStale
}

func (a *App) DeleteMark(mark store.Mark) error {
	defer a.begin()()
	return a.st.RemoveMark(mark.Kind, mark.Sender, mark.Mark)
}

// Undo puts one batch back where it came from. Rules skip these mails later.
func (a *App) Undo(batch int64) (restored, missing int, err error) {
	defer a.begin()()
	return a.undo(batch)
}

func (a *App) undo(batch int64) (restored, missing int, err error) {
	id, moves, err := a.st.BatchMoves(batch)
	if err != nil || len(moves) == 0 {
		return 0, 0, err
	}
	account, err := a.account(id)
	if err != nil {
		return 0, 0, err
	}
	a.say("%s: putting back %d mails", account.Name, len(moves))
	session, release, err := a.lease(account)
	if err != nil {
		return 0, 0, err
	}
	defer release()
	bySrc := map[string][]store.Move{}
	for _, move := range moves {
		bySrc[move.Src] = append(bySrc[move.Src], move)
	}
	var ids []int64
	for src, done := range bySrc {
		items := make([]mailbox.Item, len(done))
		for i, move := range done {
			items[i] = mailbox.Item{MessageID: move.MessageID, Validity: move.DestValid, UID: move.DestUID}
		}
		if src != "" {
			// The user can have removed this folder since.
			if failure := session.Recreate(src); failure != nil {
				err = errors.Join(err, failure)
				missing += len(done)
				continue
			}
		}
		ok, refusal := session.Restore(done[0].Folder, cmp.Or(src, mailbox.Inbox), items)
		err = errors.Join(err, refusal)
		for i, move := range done {
			if ok[i] {
				ids = append(ids, move.ID)
			} else {
				missing++
			}
		}
	}
	err = errors.Join(err, a.st.MarkUndone(ids))
	release()
	err = errors.Join(err, a.resync(account))
	return len(ids), missing, err
}
