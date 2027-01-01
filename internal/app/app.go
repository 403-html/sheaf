// Package app joins grouping, rules, the undo log and the mail servers.
package app

import (
	"cmp"
	"errors"
	"fmt"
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

func New(st *store.Store, sec Secrets, insecure bool) *App {
	a := &App{st: st, secrets: sec, insecure: insecure}
	a.progress.Store("")
	a.rev.Store(1)
	return a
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

func (a *App) Progress() string       { return a.progress.Load().(string) }
func (a *App) say(f string, v ...any) { a.progress.Store(fmt.Sprintf(f, v...)) }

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

func (p *Part) add(m *classify.Msg, first bool) {
	if first {
		p.Folder = m.Folder
	} else if p.Folder != m.Folder {
		p.Folder = ""
	}
	if m.Date >= p.Latest {
		p.Latest, p.Last = m.Date, m.Subject
	}
	if len(p.Examples) < 5 && !slices.Contains(p.Examples, m.Subject) {
		p.Examples = append(p.Examples, m.Subject)
	}
}

// holes looks at some mails only. That is enough to name the kind.
func holes(pat string, msgs []*classify.Msg) []pattern.Hole {
	var subjects []string
	for _, m := range msgs[:min(len(msgs), 40)] {
		subjects = append(subjects, m.Subject)
	}
	return pattern.Holes(strings.Fields(pat), subjects)
}

// split takes out the mails with a signal word, such as "invoice" or "failed".
func split(msgs []*classify.Msg) (plain, rest []*classify.Msg) {
	for _, m := range msgs {
		if pattern.Match(strings.Fields(pattern.Others), pattern.Parse(m.Subject)) {
			plain = append(plain, m)
		} else {
			rest = append(rest, m)
		}
	}
	return plain, rest
}

func news(msgs []*classify.Msg) bool {
	n := 0
	for _, m := range msgs {
		if m.ListUnsub {
			n++
		}
	}
	return n*2 >= len(msgs)
}

// bulk reports a sender of mass mail: with an unsubscribe header, or with many plain mails.
func bulk(plain []*classify.Msg, all int) bool {
	return len(plain) >= pattern.MinMessages && news(plain) || len(plain) >= 10 && len(plain)*4 >= all*3
}

func (r *Row) add(m *classify.Msg) {
	if len(r.msgs) == 0 {
		r.Name, r.Real = m.FromName, m.Hidden()
	}
	if r.Parts == nil {
		r.Parts = map[int64]*Part{}
	}
	if r.Parts[m.Account] == nil {
		r.Parts[m.Account] = &Part{}
	}
	r.Part.add(m, len(r.msgs) == 0)
	r.Parts[m.Account].add(m, r.Counts[m.Account] == 0)
	r.msgs = append(r.msgs, m)
	r.Counts[m.Account]++
	if !m.Seen {
		r.Unread[m.Account]++
	}
	if m.Flagged {
		r.Starred[m.Account]++
	}
}

func addresses(accounts []store.Account) (out []string) {
	for _, a := range accounts {
		out = append(out, a.Username, a.FromAddr)
	}
	return
}

// lock marks the mails that rules must not move. "Spam always" for a whole
// sender is a clear choice, so it has no lock.
func (r *Row) lock(policy classify.Policy) {
	if slices.ContainsFunc(r.msgs, func(m *classify.Msg) bool { return policy.Locked(m) != "" }) {
		r.locked = map[*classify.Msg]bool{}
	}
	add := func(list *[]string, s string, limit int) {
		if s != "" && len(*list) < limit && !slices.Contains(*list, s) {
			*list = append(*list, s)
		}
	}
	for _, m := range r.msgs {
		if why := policy.Locked(m); why != "" {
			r.locked[m] = true
			r.Locked++
			r.Parts[m.Account].Locked++
			add(&r.Locks, why, 9)
			add(&r.LockedBy, policy.BecauseLocked(m), 4)
		}
	}
}

// unlock saves that the user decided about this row. Login codes stay locked.
func (a *App) unlock(r *Row) error {
	policy, err := a.st.Policy()
	if err != nil {
		return err
	}
	changed := map[string]bool{}
	for _, m := range r.msgs {
		for why := policy.Locked(m); why != "" && why != "Security"; why = policy.Locked(m) {
			b := policy[why]
			if slices.Contains(b.Except, r.Sender) {
				break
			}
			b.Except = append(slices.Clone(b.Except), r.Sender)
			policy[why], changed[why] = b, true
		}
	}
	for name := range changed {
		if err := a.st.SetBuiltin(name, policy[name]); err != nil {
			return err
		}
	}
	r.locked, r.Locked, r.Locks, r.LockedBy = nil, 0, nil, nil
	r.lock(policy)
	return nil
}

// wide reports a pattern that takes any subject of the sender.
func wide(pat string) bool { return pat == pattern.Rest || pat == pattern.Others }

// bans reports a rule that sends a whole sender to spam.
func bans(r store.Rule) bool { return r.Action == "spam" && r.Pattern == pattern.Rest }

// Build sorts all mails into rows. The first matching group wins.
func Build(msgs []*classify.Msg, rules []store.Rule, marks []store.Mark, accounts []store.Account, policy classify.Policy) []*Row {
	known := classify.NewKnown(msgs, policy, addresses(accounts)...)
	checked, robot := map[string]bool{}, map[string]bool{}
	for _, m := range marks {
		if m.Mark == "checked" {
			checked[m.Kind+"\n"+m.Sender+"\n"+m.Reason] = true
		} else {
			robot[m.Kind+"\n"+m.Sender] = true
		}
	}
	// A shop that writes often and never answers is not a person.
	sent, answers, human := map[string]int{}, map[string]bool{}, map[string]bool{}
	for _, m := range msgs {
		id := m.Kind + "\n" + m.FromAddr
		sent[id]++
		answers[id] = answers[id] || classify.Answered(m)
		human[id] = human[id] || classify.Human(m)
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
	reasons := func(r *Row, why ...string) {
		for _, w := range why {
			if !slices.Contains(r.Reasons, w) {
				r.Reasons = append(r.Reasons, w)
			}
		}
	}
	// A pattern that the user moved to a group. This wins over the group of the sender.
	bySender, moved := map[string][]store.Rule{}, map[string][]store.Rule{}
	for _, r := range rules {
		if g, ok := strings.CutPrefix(r.Action, toGroup); !ok {
			bySender[r.Sender] = append(bySender[r.Sender], r)
		} else if !policy[g].Off {
			moved[r.Sender] = append(moved[r.Sender], r)
		}
	}
	for _, rs := range moved {
		sort.SliceStable(rs, func(i, j int) bool {
			return pattern.Fixed(strings.Fields(rs[i].Pattern)) > pattern.Fixed(strings.Fields(rs[j].Pattern))
		})
	}
	placed := func(m *classify.Msg) bool {
		if len(moved[m.FromAddr]) == 0 {
			return false
		}
		t := pattern.Parse(m.Subject)
		for _, ru := range moved[m.FromAddr] {
			if !pattern.Match(strings.Fields(ru.Pattern), t) {
				continue
			}
			g, name := Protected, strings.TrimPrefix(ru.Action, toGroup)
			if name == "People" {
				g = People
			}
			r := row(g, m.Kind, m.FromAddr, ru.Pattern)
			r.add(m)
			if g == Protected {
				reasons(r, name)
			}
			return true
		}
		return false
	}
	// Mail that fits a rule is not from a person, also if it is the only one now.
	ruled := func(m *classify.Msg) bool {
		return slices.ContainsFunc(bySender[m.FromAddr], func(r store.Rule) bool {
			return pattern.Match(strings.Fields(r.Pattern), pattern.Parse(m.Subject))
		})
	}
	// "Spam always" for a whole sender takes all its mail, but never security mail or a protected group.
	banned := func(m *classify.Msg) bool {
		return policy.Locked(m) != "Security" && policy.Protected(m) == "" && slices.ContainsFunc(bySender[m.FromAddr], func(r store.Rule) bool {
			return bans(r) && (r.Account == 0 || r.Account == m.Account)
		}) && !slices.ContainsFunc(bySender[m.FromAddr], func(r store.Rule) bool {
			return !bans(r) && r.Pattern != pattern.Others && r.Pattern != pattern.Rest && pattern.Match(strings.Fields(r.Pattern), pattern.Parse(m.Subject))
		})
	}
	own := map[string]bool{}
	for _, a := range addresses(accounts) {
		own[strings.ToLower(a)] = a != ""
	}
	auto := map[string][]*classify.Msg{}
	for _, m := range msgs {
		if banned(m) {
			if !placed(m) {
				r := row(Patterned, "", m.FromAddr, pattern.Rest)
				r.add(m)
			}
			continue
		}
		id := m.Kind + "\n" + m.FromAddr
		// A check covers only the reasons that the user saw.
		why := slices.DeleteFunc(known.Suspicious(m), func(r string) bool { return checked[id+"\n"+r] })
		if len(why) > 0 {
			r := row(Suspicious, m.Kind, m.FromAddr, "")
			r.add(m)
			reasons(r, why...)
		} else if placed(m) {
			continue
		} else if own[strings.ToLower(m.FromAddr)] && (m.Folder != "" || (m.AuthPass || m.Kept) && policy.Protected(m) == "") {
			// In the inbox, such a mail can be a fake, so without a proof it stays in sight there.
			r := row(People, "sent", m.FromAddr, "")
			r.Mine = true
			r.add(m)
		} else if p := policy.Protected(m); p != "" {
			// One row for each kind: a sign-in to a bank is Security, its payments are not.
			r := row(Protected, m.Kind, m.FromAddr, "="+p)
			r.Pattern = ""
			r.add(m)
			reasons(r, p)
			if w := policy.Because(m); w != "" && len(r.Because) < 4 && !slices.Contains(r.Because, w) {
				r.Because = append(r.Because, w)
			}
		} else if !policy.Person(m, robot[id] || !human[id] || ruled(m) || sent[id] >= pattern.MinMessages && !answers[id] && classify.Service(m.Sender())) {
			auto[m.FromAddr] = append(auto[m.FromAddr], m)
		} else {
			row(People, m.Kind, m.FromAddr, "").add(m)
		}
	}

	for sender, ms := range auto {
		var templates [][]string
		others := false // the user has a rule for the rest
		for _, r := range bySender[sender] {
			if r.Pattern == pattern.Others {
				others = true
				continue
			}
			templates = append(templates, strings.Fields(r.Pattern))
		}
		sort.SliceStable(templates, func(i, j int) bool { return pattern.Fixed(templates[i]) > pattern.Fixed(templates[j]) })
		var rest []*classify.Msg
		var toks [][]string
		put := func(pat string, m *classify.Msg) {
			r := row(Patterned, "", sender, pat)
			r.add(m)
		}
	next:
		for _, m := range ms {
			t := pattern.Parse(m.Subject)
			for _, tpl := range templates {
				if pattern.Match(tpl, t) {
					put(strings.Join(tpl, " "), m)
					continue next
				}
			}
			rest = append(rest, m)
			toks = append(toks, t)
		}
		var left []*classify.Msg
		for _, c := range pattern.Group(toks) {
			ok := len(c.Members) >= pattern.MinMessages && pattern.Fixed(c.Template) >= pattern.MinFixed
			sort.Ints(c.Members)
			for _, i := range c.Members {
				if ok {
					put(strings.Join(c.Template, " "), rest[i])
				} else {
					left = append(left, rest[i])
				}
			}
		}
		// Newsletters have a new subject each time. They make one row, not a mix.
		if plain, rest := split(left); others || bulk(plain, len(left)) {
			left = rest
			for _, m := range plain {
				put(pattern.Others, m)
			}
		}
		// What is left can still share a text with a changing part of any length.
		if !others {
			var free [][]string
			for _, m := range left {
				free = append(free, pattern.Parse(m.Subject))
			}
			taken := map[int]bool{}
			for _, c := range pattern.Gaps(free) {
				for _, i := range c.Members {
					put(strings.Join(c.Template, " "), left[i])
					taken[i] = true
				}
			}
			var still []*classify.Msg
			for i, m := range left {
				if !taken[i] {
					still = append(still, m)
				}
			}
			left = still
		}
		g := Leftover
		if len(left) == 1 {
			g = Single
		}
		for _, m := range left {
			row(g, "", sender, "").add(m)
		}
	}

	out := make([]*Row, 0, len(rows))
	for _, r := range rows {
		if r.Pattern != "" {
			r.Holes = holes(r.Pattern, r.msgs)
		}
		if r.Group == Patterned {
			r.lock(policy)
			for _, ru := range bySender[r.Sender] {
				if ru.Pattern != r.Pattern {
					continue
				}
				for _, ac := range accounts {
					// A rule for one account wins over a rule for all accounts.
					if _, set := r.Decisions[ac.ID]; ru.Account == ac.ID || ru.Account == 0 && !set {
						r.Decisions[ac.ID] = Decision{ru.Action, ru.ID, ru.Account == 0}
					}
				}
			}
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if x.Group != y.Group {
			return x.Group < y.Group
		}
		if len(x.msgs) != len(y.msgs) {
			return len(x.msgs) > len(y.msgs)
		}
		return x.Key < y.Key
	})
	return out
}

// ourSpam reports spam that the user already decided about: Sheaf moved it, or a "Spam always" rule fits.
func ourSpam(rules []store.Rule, sent map[string]bool) func(*classify.Msg) bool {
	by := map[string][]store.Rule{}
	for _, r := range rules {
		if r.Action == "spam" {
			by[r.Sender] = append(by[r.Sender], r)
		}
	}
	return func(m *classify.Msg) bool {
		return m.MessageID != "" && sent[store.MailKey(m.Account, m.MessageID)] || slices.ContainsFunc(by[m.FromAddr], func(r store.Rule) bool {
			return (r.Account == 0 || r.Account == m.Account) && pattern.Match(strings.Fields(r.Pattern), pattern.Parse(m.Subject))
		})
	}
}

// spamRows groups the spam folder by sender. The provider can be wrong, so
// a sender that also writes to the inbox is marked, unless it looks fake.
// Mail that the user or a rule sent there gets its own row.
func spamRows(spam, inbox []*classify.Msg, ours func(*classify.Msg) bool, policy classify.Policy, accounts []store.Account) []*Row {
	known := classify.NewKnown(inbox, policy, addresses(accounts)...)
	friends := map[string]bool{}
	for _, m := range inbox {
		friends[m.Kind+"\n"+m.FromAddr] = true
	}
	rows := map[string]*Row{}
	var out []*Row
	for _, m := range spam {
		key, own := fmt.Sprintf("%d|%s|%s|", Spam, m.Kind, m.FromAddr), ours(m)
		if own {
			key += "ours"
		}
		r := rows[key]
		if r == nil {
			r = &Row{Key: key, Group: Spam, Kind: m.Kind, Sender: m.FromAddr, Reasons: []string{}, Ours: own, Good: !own && friends[m.Kind+"\n"+m.FromAddr],
				Counts: map[int64]int{}, Unread: map[int64]int{}, Starred: map[int64]int{}, Decisions: map[int64]Decision{}}
			rows[key] = r
			out = append(out, r)
		}
		r.add(m)
		for _, why := range known.Suspicious(m) {
			r.Good = false
			if !slices.Contains(r.Reasons, why) {
				r.Reasons = append(r.Reasons, why)
			}
		}
	}
	for _, r := range out {
		if r.Good {
			r.Reasons = append(r.Reasons, "This sender also writes to your inbox")
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Good && !out[j].Good })
	return out
}

// BuiltinRule is one built-in rule for the page.
type BuiltinRule struct {
	Name    string         `json:"name"`
	Default bool           `json:"default"`
	Terms   classify.Terms `json:"terms"`
	classify.Builtin
}

func builtins(p classify.Policy) []BuiltinRule {
	out := []BuiltinRule{}
	for _, n := range p.Names() {
		b := p[n]
		r := BuiltinRule{n, b.IsDefault(), classify.AllTerms()[n], b}
		if r.Also == nil {
			r.Also = []string{}
		}
		if r.Except == nil {
			r.Except = []string{}
		}
		out = append(out, r)
	}
	return out
}

func (a *App) SetBuiltin(name string, b classify.Builtin) error {
	defer a.begin()()
	policy, err := a.st.Policy()
	if err != nil {
		return err
	}
	if !policy.Has(name) {
		return errors.New("Unknown rule") // removed on another page
	}
	if err := b.Check(name); err != nil {
		return err
	}
	b.Title, b.Icon = policy[name].Title, policy[name].Icon
	return a.st.SetBuiltin(name, b)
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
	acc, e1 := a.st.Accounts()
	msgs, e2 := a.st.Messages(store.Inbox)
	spam, e5 := a.st.Messages(store.Spam)
	rules, e3 := a.st.Rules()
	marks, e4 := a.st.Marks()
	policy, e6 := a.st.Policy()
	sent, e7 := a.st.SentToSpam()
	if err := errors.Join(e1, e2, e3, e4, e5, e6, e7); err != nil {
		return nil, nil, nil, err
	}
	for _, ac := range acc {
		moved, err := a.st.MovedTo(ac.ID, mailbox.Inbox)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, m := range msgs {
			m.Kept = m.Kept || m.Account == ac.ID && m.Folder == "" && moved[m.MessageID]
		}
	}
	if c := change; c != nil {
		rules = append(slices.DeleteFunc(rules, func(r store.Rule) bool {
			return r.ID == c.ID || r.Sender == c.Sender && r.Pattern == c.Pattern && (r.Account == c.Account || c.Account == 0)
		}), *c)
		if c.ID == draftID {
			p, more := machine(c.Sender, msgs, policy)
			policy, marks = p, append(marks, more...)
		}
	}
	return append(Build(msgs, rules, marks, acc, policy), spamRows(spam, msgs, ourSpam(rules, sent), policy, acc)...), acc, rules, nil
}

func (a *App) State() (*State, error) {
	rev := a.rev.Load()
	ix, err := a.indexed()
	if err != nil {
		return nil, err
	}
	b, e1 := a.st.Batches()
	marks, e2 := a.st.Marks()
	unsubs, e3 := a.Unsubscribable()
	policy, e4 := a.st.Policy()
	prefs, e5 := a.st.Prefs()
	sweeps, e6 := a.st.Sweeps()
	gone, e7 := a.st.Unsubs()
	if err := errors.Join(e1, e2, e3, e4, e5, e6, e7); err != nil {
		return nil, err
	}
	fresh, since, err := a.fresh(ix.rows, ix.accounts)
	if err != nil {
		return nil, err
	}
	delete(prefs, visitsPref)
	left := []Left{}
	for k, at := range gone {
		kind, sender, _ := strings.Cut(k, "\n")
		left = append(left, Left{kind, sender, at})
	}
	slices.SortFunc(left, func(a, b Left) int { return cmp.Compare(a.Sender+a.Kind, b.Sender+b.Kind) })
	acc := make([]store.Account, len(ix.accounts)) // the index is shared, so copy
	for i, ac := range ix.accounts {
		acc[i] = sending(ac)
	}
	return &State{rev, acc, len(unsubs), ix.rows, ix.rules, marks, sweeps, left, builtins(policy), prefs, b, ix.size, ix.used, len(ix.items), fresh, since, newest(ix.rows), a.SitesInfo()}, nil
}

// ---- accounts ----

func (a *App) open(ac store.Account) (*mailbox.Session, error) {
	pw, err := a.secrets.Get(secretKey(ac))
	if err != nil {
		return nil, fmt.Errorf("cannot read the saved password: %w", err)
	}
	return a.dial(ac, pw)
}

func (a *App) dial(ac store.Account, pw string) (*mailbox.Session, error) {
	return mailbox.Open(a.config(ac, pw))
}

func (a *App) config(ac store.Account, pw string) mailbox.Config {
	sec := ac.Security
	if a.insecure {
		sec = "insecure"
	}
	return mailbox.Config{Host: ac.Host, Port: ac.Port, Security: sec, Username: ac.Username, Password: pw}
}

func secretKey(ac store.Account) string { return ac.Username + "@" + ac.Host }

// AddAccount tests the login before it saves anything. The note is set if
// reading works, but sending does not.
func (a *App) AddAccount(ac store.Account, password string) (note string, err error) {
	// No lock here: the first scan of a big mailbox can take minutes.
	ac.Name, ac.Host, ac.Username = strings.TrimSpace(ac.Name), strings.ToLower(strings.TrimSpace(ac.Host)), strings.TrimSpace(ac.Username)
	switch {
	case ac.Host == "" || ac.Username == "" || password == "":
		return "", errors.New("server, user name and password are required")
	case strings.ContainsAny(ac.Host, "/: \t") || ac.Port < 1 || ac.Port > 65535:
		return "", errors.New("the server name or the port is not valid")
	case ac.Kind != "work" && ac.Kind != "private":
		return "", errors.New("the account type must be work or private")
	case ac.Security != "tls" && ac.Security != "starttls" || ac.SMTPHost != "" && ac.SMTPSecurity != "tls" && ac.SMTPSecurity != "starttls":
		return "", errors.New("the connection must use TLS or STARTTLS")
	}
	if ac.Name == "" {
		ac.Name = ac.Username
	}
	have, err := a.st.Accounts()
	if err != nil {
		return "", err
	}
	known := func(user string) bool {
		return slices.ContainsFunc(have, func(h store.Account) bool { return h.Host == ac.Host && h.Username == user })
	}
	errKnown := errors.New("this account is already in the list")
	if known(ac.Username) {
		return "", errKnown
	}
	if ac.Host == "imap.gmail.com" {
		password = strings.ReplaceAll(password, " ", "") // Google shows the app password with spaces
	}
	ac.SMTPHost, ac.FromAddr = strings.ToLower(strings.TrimSpace(ac.SMTPHost)), strings.TrimSpace(ac.FromAddr)
	if ac.SMTPHost == "" {
		ac.SMTPHost, ac.SMTPPort, ac.SMTPSecurity = guessSMTP(ac.Host)
	}
	if ac.FromAddr == "" && strings.Contains(ac.Username, "@") {
		ac.FromAddr = ac.Username
	}
	s, err := a.dial(ac, password)
	// Some servers want the full address, although their settings say otherwise.
	if errors.Is(err, mailbox.ErrLogin) && !strings.Contains(ac.Username, "@") && strings.Contains(ac.FromAddr, "@") {
		full := ac
		full.Username = ac.FromAddr
		if s2, err2 := a.dial(full, password); err2 == nil {
			s, err, ac.Username = s2, nil, full.Username
		}
	}
	if err != nil {
		return "", err
	}
	defer s.Close()
	if known(ac.Username) {
		return "", errKnown
	}
	if err := s.CanMove(); err != nil {
		return "", err
	}
	if err := a.secrets.Set(secretKey(ac), password); err != nil {
		return "", fmt.Errorf("cannot save the password: %w", err)
	}
	if err := a.st.AddAccount(&ac); err != nil {
		return "", errors.Join(err, a.secrets.Delete(secretKey(ac)))
	}
	a.rev.Add(1)
	a.index.drop()
	if err := a.st.SetSending(ac); err != nil {
		return "", err
	}
	if err := mailbox.CheckSMTP(a.smtp(ac, password)); err != nil {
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
	for id, s := range a.reader.open {
		s.Close()
		delete(a.reader.open, id)
	}
	a.threads.mu.Lock()
	defer a.threads.mu.Unlock()
	for id, s := range a.threads.open {
		s.Close()
		delete(a.threads.open, id)
	}
	return a.st.Close()
}

func (a *App) RemoveAccount(id int64) error {
	defer a.begin()()
	ac, err := a.account(id)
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
	if err := a.secrets.Delete(secretKey(ac)); err != nil {
		return fmt.Errorf("the account is removed, but its password is still saved: %w", err)
	}
	return nil
}

func (a *App) account(id int64) (store.Account, error) {
	all, err := a.st.Accounts()
	for _, ac := range all {
		if ac.ID == id {
			return ac, nil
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
func (r *Result) count(to, n int) {
	switch to {
	case store.ToTrash:
		r.Deleted += n
	case store.ToSpam:
		r.Spam += n
	case store.ToFolder:
		r.Filed += n
	default:
		r.Archived += n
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
	if r := a.running; r != nil {
		a.scanMu.Unlock()
		<-r.done
		return r.res, r.err
	}
	if !a.op.TryLock() {
		a.scanMu.Unlock()
		return nil, ErrBusy
	}
	r := &scanRun{done: make(chan struct{}), err: errors.New("The scan stopped")}
	a.running = r
	a.scanMu.Unlock()
	defer func() {
		a.scanMu.Lock()
		a.running = nil
		a.end()
		a.scanMu.Unlock()
		close(r.done)
	}()
	go a.freshSites()
	r.res, r.err = a.scan()
	return r.res, r.err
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
	fail := func(ac store.Account, err error) {
		msg := ""
		if err != nil {
			msg = err.Error()
			res.Errors = append(res.Errors, ac.Name+": "+msg)
		}
		if err := a.st.ScanResult(ac.ID, msg); err != nil {
			res.Errors = append(res.Errors, err.Error())
		}
	}
	var good []store.Account
	for _, ac := range accounts {
		n, err := a.sync(ac)
		res.New += n
		fail(ac, err)
		if err == nil {
			good = append(good, ac)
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
	for _, ac := range good {
		err := a.runRules(res, ac, rows)
		if err == nil {
			var n int
			n, err = a.sweep(ac, rows, sweeps, true)
			res.Deleted += n
		}
		if err == nil {
			err = a.file(ac, res)
		}
		if err != nil {
			fail(ac, err)
		}
	}
	return res, a.st.Tidy()
}

func (a *App) sync(ac store.Account) (int, error) {
	a.say("%s: connecting", ac.Name)
	s, release, err := a.lease(ac)
	if err != nil {
		return 0, err
	}
	defer release()
	spam, err := s.SpamFolders(ac.Spam)
	if err != nil {
		return 0, err
	}
	archive, err := s.FindArchive(ac.Archive)
	if err != nil {
		archive = "" // a missing archive must not stop the scan
	}
	filed, err := s.Filed(append(slices.Clone(spam), archive))
	if err != nil {
		return 0, err
	}
	if s.Gmail() {
		names, err := a.labelsOf(ac.ID)
		if err != nil {
			return 0, err
		}
		all, err := s.UserFolders(nil)
		if err != nil {
			return 0, err
		}
		filed = slices.DeleteFunc(names, func(n string) bool { return !slices.Contains(all, n) })
	}
	inboxes := append([]string{""}, filed...)
	// Resolves moves that a crash or a lost connection left open.
	open, err := a.st.Unsettled(ac.ID)
	if err != nil {
		return 0, err
	}
	for _, src := range open {
		if slices.Contains(inboxes, src) {
			continue
		}
		box, err := s.Folder(src, true)
		if mailbox.Refused(err) {
			box, err = &mailbox.Box{}, nil // the folder is gone, and so are its mails
		}
		if err == nil {
			err = a.st.Settle(ac.ID, src, box.Validity, box.All, 0, nil)
		}
		if err != nil {
			return 0, err
		}
	}
	n := 0
	for _, f := range inboxes {
		box, err := s.Folder(cmp.Or(f, mailbox.Inbox), true)
		if f != "" && mailbox.Refused(err) {
			continue // one closed folder must not stop the scan
		}
		if err != nil {
			return n, err
		}
		if err := a.st.Settle(ac.ID, f, box.Validity, box.All, 0, nil); err != nil {
			return n, err
		}
		m, err := a.fetch(ac, s, store.Inbox, f, box)
		n += m
		if err != nil {
			return n, err
		}
	}
	if err := errors.Join(a.st.DropEmpty(ac.ID), a.saveFolders(ac, s, spam, filed), a.st.Keep(store.Inbox, ac.ID, inboxes), a.st.Keep(store.Spam, ac.ID, spam)); err != nil {
		return n, err
	}
	for _, f := range spam {
		box, err := s.Folder(f, true)
		if err != nil {
			return n, err
		}
		if _, err = a.fetch(ac, s, store.Spam, f, box); err != nil {
			return n, err
		}
	}
	return n, a.findSpamLinks(ac, s)
}

func (a *App) fetch(ac store.Account, s *mailbox.Session, in store.Table, folder string, box *mailbox.Box) (int, error) {
	missing, removed, err := a.st.Sync(in, ac.ID, folder, box.Validity, box.UIDs, box.Flagged, box.Seen)
	if err != nil {
		return 0, err
	}
	if len(missing)+removed > 0 {
		a.rev.Add(1)
	}
	// The newest mails come first, and the page shows each part at once.
	slices.SortFunc(missing, func(x, y uint32) int { return cmp.Compare(y, x) })
	n := 0
	for c := range slices.Chunk(missing, 200) {
		a.say("%s: reading %d of %d new mails", ac.Name, n, len(missing))
		msgs, err := s.Headers(box, c)
		if err != nil {
			return n, err
		}
		for _, m := range msgs {
			m.Folder = folder
		}
		if err := a.st.AddMessages(in, ac.ID, msgs); err != nil {
			return n, err
		}
		n += len(msgs)
		a.rev.Add(1)
		a.index.drop()
	}
	return n, nil
}

// ruleless lists the folders that no archive rule touches.
func ruleless(ac store.Account) map[string]bool {
	out := map[string]bool{}
	for _, name := range strings.Split(ac.RulesOff, "\n") {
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
func movable(m *classify.Msg, keepStarred bool) bool {
	return !(m.Flagged && keepStarred) && m.MessageID != ""
}

func (a *App) archive(ac store.Account, jobs []job, automatic bool) (int, error) {
	return a.move(ac, jobs, automatic, store.ToArchive)
}

// move takes inbox mails to the archive, trash or spam, and logs them for undo.
func (a *App) move(ac store.Account, jobs []job, automatic bool, to int) (int, error) {
	return a.moveTo(ac, jobs, automatic, to, "")
}

// moveTo is move, but ToFolder also needs the name of the folder.
func (a *App) moveTo(ac store.Account, jobs []job, automatic bool, to int, target string) (int, error) {
	policy, err := a.st.Policy()
	if err != nil {
		return 0, err
	}
	stars := policy.KeepStarred()
	total := 0
	for i := range jobs {
		jobs[i].msgs = slices.DeleteFunc(jobs[i].msgs, func(m *classify.Msg) bool { return !jobs[i].all && !movable(m, stars) })
		total += len(jobs[i].msgs)
	}
	if total == 0 {
		return 0, nil
	}
	s, release, err := a.lease(ac)
	if err != nil {
		return 0, err
	}
	defer release()
	find, doing := func() (string, error) { return s.ArchiveFolder(ac.Archive) }, "archiving"
	switch to {
	case store.ToTrash:
		find, doing = s.TrashFolder, "deleting"
	case store.ToSpam:
		find, doing = func() (string, error) { return s.SpamFolder(ac.Spam) }, "moving to spam"
	case store.ToFolder:
		find, doing = func() (string, error) { return target, s.Exists(target) }, "moving"
	}
	folder, err := find()
	if err != nil {
		return 0, err
	}
	a.rev.Add(1)
	defer a.st.DropEmpty(ac.ID)
	var sources []string
	for _, j := range jobs {
		for _, m := range j.msgs {
			if m.Folder != folder && !slices.Contains(sources, m.Folder) {
				sources = append(sources, m.Folder)
			}
		}
	}
	slices.Sort(sources) // the inbox is first
	n, batches := 0, make([]int64, len(jobs))
	for _, src := range sources {
		name := cmp.Or(src, mailbox.Inbox)
		box, err := s.Folder(name, false)
		if err != nil {
			return n, err
		}
		// The folder can change after the scan, so check each mail again.
		type one struct {
			m   *classify.Msg
			job int
		}
		var ms []one
		taken := map[uint32]bool{}
		for i, j := range jobs {
			for _, m := range j.msgs {
				if m.Folder == src && m.UIDValidity == box.Validity && box.All[m.UID] && !taken[m.UID] && (j.all || !(stars && box.Flagged[m.UID])) {
					taken[m.UID] = true
					ms = append(ms, one{m, i})
				}
			}
		}
		// Mails of all jobs go to the server together. Each job has its own line in the undo log.
		for c := range slices.Chunk(ms, mailbox.Chunk) {
			a.say("%s: %s %d of %d mails", ac.Name, doing, n, total)
			var u []uint32
			part := map[int][]*classify.Msg{}
			for _, x := range c {
				u = append(u, x.m.UID)
				part[x.job] = append(part[x.job], x.m)
			}
			for i, j := range jobs {
				if len(part[i]) == 0 {
					continue
				}
				if batches[i] == 0 {
					if batches[i], err = a.st.NewBatch(ac.ID, j.title, j.rule, automatic, to); err != nil {
						return n, err
					}
				}
				if err := a.st.LogPending(batches[i], ac.ID, folder, part[i]); err != nil {
					return n, err
				}
			}
			destValid, dest, moveErr := s.Transfer(u, folder)
			// Ask the server what is left. If this fails, the next scan settles it.
			left, err := s.Folder(name, false)
			if err != nil {
				return n, errors.Join(moveErr, err)
			}
			if err := a.st.Settle(ac.ID, src, left.Validity, left.All, destValid, dest); err != nil {
				return n, errors.Join(moveErr, err)
			}
			for _, x := range c {
				if !left.All[x.m.UID] {
					n++
					jobs[x.job].moved++
				}
			}
			if moveErr != nil {
				return n, moveErr
			}
		}
	}
	return n, nil
}

// ---- decisions ----

type Request struct {
	Rev     int64  `json:"rev"`
	Key     string `json:"key"`
	Account int64  `json:"account"` // 0 means all accounts
	Action  string `json:"action"`
}

// Decide runs one button click. A click on an old list has no effect.
func (a *App) Decide(q Request) (*Result, error) {
	defer a.begin()()
	if q.Rev != a.rev.Load() {
		return nil, ErrStale
	}
	return a.decide(q, -1)
}

// decide refuses a row that has more mails than the user saw. -1 skips this check.
func (a *App) decide(q Request, seen int) (*Result, error) {
	rs, errs := a.decideAll([]Step{{Key: q.Key, Account: q.Account, Action: q.Action, Seen: seen}})
	return rs[0], errs[0]
}

// target tells where the mails of an action go. Without one, the action moves no mail or brings it back.
func target(action string) (to int, ok bool) {
	switch action {
	case "once", "always":
		return store.ToArchive, true
	case "trash":
		return store.ToTrash, true
	case "spam":
		return store.ToSpam, true
	}
	return 0, false
}

// decideAll does decisions for several rows. All moves must have the same target, so they go together.
func (a *App) decideAll(qs []Step) ([]*Result, []error) {
	out, errs := make([]*Result, len(qs)), make([]error, len(qs))
	rows, accounts, _, err := a.rows()
	if err != nil {
		for i := range errs {
			errs[i] = err
		}
		return out, errs
	}
	jobs, owner := map[int64][]job{}, map[int64][]int{}
	to := 0
	for i, q := range qs {
		r, err := a.decidable(rows, q)
		if err != nil {
			errs[i] = err
			continue
		}
		dest, moves := target(q.Action)
		if !moves {
			out[i], errs[i] = a.mark(r, q)
			continue
		}
		to = dest
		out[i] = &Result{Errors: []string{}}
		if q.Action == "always" {
			if !wide(r.Pattern) {
				if errs[i] = a.unlock(r); errs[i] != nil {
					continue
				}
			}
			if errs[i] = a.st.SetRule(store.Rule{Account: q.Account, Sender: r.Sender, Pattern: r.Pattern, Action: "archive"}); errs[i] != nil {
				continue
			}
		}
		for id, j := range a.rowJobs(out[i], r, accounts, q.Account, q.Action == "always", to) {
			jobs[id], owner[id] = append(jobs[id], j), append(owner[id], i)
		}
	}
	a.moveJobs(accounts, jobs, to, func(ac int64, k int) *Result { return out[owner[ac][k]] })
	return out, errs
}

// moveJobs moves the mails of several rows. "of" gives the result of a job.
func (a *App) moveJobs(accounts []store.Account, jobs map[int64][]job, to int, of func(account int64, k int) *Result) {
	for _, ac := range accounts {
		js := jobs[ac.ID]
		size := make([]int, len(js))
		for k := range js {
			size[k] = len(js[k].msgs)
		}
		_, err := a.move(ac, js, false, to)
		for k, j := range js {
			res := of(ac.ID, k)
			res.count(to, j.moved)
			res.Skipped += size[k] - j.moved
			if err != nil && j.moved < size[k] {
				res.Errors = append(res.Errors, ac.Name+": "+err.Error())
			}
		}
	}
}

// decidable finds the row of a decision, as the user saw it.
func (a *App) decidable(rows []*Row, q Step) (*Row, error) {
	i := slices.IndexFunc(rows, func(r *Row) bool { return r.Key == q.Key })
	if i < 0 {
		return nil, ErrStale
	}
	r, seen := rows[i], q.Seen
	if seen >= 0 {
		for _, m := range r.msgs {
			if q.Account == 0 || q.Account == m.Account {
				seen--
			}
		}
		if seen < 0 {
			return nil, ErrStale
		}
	}
	if q.Account != 0 {
		if _, err := a.account(q.Account); err != nil {
			return nil, err
		}
	}
	allowed := map[int][]string{
		Suspicious: {"checked", "trash", "spam"}, Protected: {"once"}, Patterned: {"always", "keep", "once"}, Leftover: {"once"}, Single: {"once"}, People: {"once", "automated"}, Spam: {"inbox", "trash"},
	}
	if !slices.Contains(allowed[r.Group], q.Action) {
		return nil, errors.New("this group does not allow that action")
	}
	return r, nil
}

// mark does the decisions that move no mail to another folder of the list.
func (a *App) mark(r *Row, q Step) (*Result, error) {
	res := &Result{Errors: []string{}}
	switch q.Action {
	case "checked":
		var ms []store.Mark
		for _, why := range r.Reasons {
			ms = append(ms, store.Mark{Kind: r.Kind, Sender: r.Sender, Mark: "checked", Reason: why})
		}
		return res, a.st.AddMarks(ms)
	case "automated":
		return res, a.st.AddMarks([]store.Mark{{Kind: r.Kind, Sender: r.Sender, Mark: "automated"}})
	case "keep":
		return res, a.st.SetRule(store.Rule{Account: q.Account, Sender: r.Sender, Pattern: r.Pattern, Action: "keep"})
	}
	return a.rescue(slices.DeleteFunc(slices.Clone(r.msgs), func(m *classify.Msg) bool { return q.Account != 0 && m.Account != q.Account }))
}

// codes finds login codes between other mails, so that one click does not take
// them too. In a row with only codes, the user sees what moves.
func (a *App) codes(r *Row) map[*classify.Msg]bool {
	policy, err := a.st.Policy()
	out := map[*classify.Msg]bool{}
	for _, m := range r.msgs {
		if err != nil || policy.Locked(m) == "Security" {
			out[m] = true
		}
	}
	if err == nil && len(out) == len(r.msgs) {
		return nil
	}
	return out
}

// rowJobs lists the mails of one row that can move, for each account. Account 0 means all accounts.
// A rule skips the folders where the user switched the rules off.
func (a *App) rowJobs(res *Result, r *Row, accounts []store.Account, account int64, rule bool, to int) map[int64]job {
	title := r.Sender
	if r.Pattern != "" {
		title += ": " + r.Pattern
	}
	stay := r.locked
	if !rule && to == store.ToArchive {
		stay = a.codes(r)
	} else if to == store.ToSpam && r.Pattern == pattern.Rest {
		stay = nil
	}
	out := map[int64]job{}
	for _, ac := range accounts {
		if account != 0 && account != ac.ID {
			continue
		}
		var held map[string]bool // only rules leave these folders alone
		if rule {
			held = ruleless(ac)
		}
		j := job{title: title}
		for _, m := range r.msgs {
			if m.Account == ac.ID && held[m.Folder] {
				res.Held++
			} else if m.Account == ac.ID && stay[m] {
				res.Locked++
			} else if m.Account == ac.ID {
				j.msgs = append(j.msgs, m)
			}
		}
		if len(j.msgs) > 0 {
			out[ac.ID] = j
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
	for _, n := range rules {
		for _, b := range rules {
			if b.ID != n.ID && !gone[b.ID] && b.Sender == n.Sender && b.Action == n.Action && (b.Account == n.Account || b.Account == 0) &&
				pattern.Covers(strings.Fields(b.Pattern), strings.Fields(n.Pattern)) {
				gone[n.ID] = true
				if err := a.st.DeleteRule(n.ID); err != nil {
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
	for _, r := range rules {
		if r.ID == id {
			r.Account = 0
			return a.st.SetRule(r)
		}
	}
	return ErrStale
}

func (a *App) DeleteMark(m store.Mark) error {
	defer a.begin()()
	return a.st.RemoveMark(m.Kind, m.Sender, m.Mark)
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
	ac, err := a.account(id)
	if err != nil {
		return 0, 0, err
	}
	a.say("%s: putting back %d mails", ac.Name, len(moves))
	s, release, err := a.lease(ac)
	if err != nil {
		return 0, 0, err
	}
	defer release()
	bySrc := map[string][]store.Move{}
	for _, m := range moves {
		bySrc[m.Src] = append(bySrc[m.Src], m)
	}
	var ids []int64
	for src, ms := range bySrc {
		items := make([]mailbox.Item, len(ms))
		for i, m := range ms {
			items[i] = mailbox.Item{MessageID: m.MessageID, Validity: m.DestValid, UID: m.DestUID}
		}
		if src != "" {
			// The user can have removed this folder since.
			if e := s.Recreate(src); e != nil {
				err = errors.Join(err, e)
				missing += len(ms)
				continue
			}
		}
		ok, e := s.Restore(ms[0].Folder, cmp.Or(src, mailbox.Inbox), items)
		err = errors.Join(err, e)
		for i, m := range ms {
			if ok[i] {
				ids = append(ids, m.ID)
			} else {
				missing++
			}
		}
	}
	err = errors.Join(err, a.st.MarkUndone(ids))
	release()
	err = errors.Join(err, a.resync(ac))
	return len(ids), missing, err
}
