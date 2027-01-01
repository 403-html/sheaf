package groups

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/store"
)

const (
	holeMails  = 40 // mails that holes reads
	ToGroup    = "group:"
	ToPatterns = "Patterns" // not a protected group: the app sorts the mail itself
)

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

// Wide reports a pattern that takes any subject of the sender.
func Wide(pat string) bool { return pat == pattern.Rest || pat == pattern.Others }

// writer is a sender in one kind of account, because work and private mail are apart.
type writer struct{ kind, addr string }

func writerOf(msg *classify.Msg) writer { return writer{msg.Kind, msg.FromAddr} }

// habits is what all mails of a writer tell about it.
type habits struct {
	mails          int
	answers, human bool
}

// sorter puts each mail into one row.
type sorter struct {
	policy   classify.Policy
	accounts []store.Account
	known    *classify.Known
	rows     map[string]*Row
	habits   map[writer]habits
	checked  map[writer][]string // the reasons that the user saw and accepted
	robots   map[writer]bool     // the user said: not a person
	own      map[string]bool     // the addresses of the user
	rules    map[string][]store.Rule
	moved    map[string][]store.Rule // the patterns that the user moved to a group
}

// Build sorts all mails into rows. The first matching group wins.
func Build(msgs []*classify.Msg, rules []store.Rule, marks []store.Mark, accounts []store.Account, policy classify.Policy) []*Row {
	mine := Addresses(accounts)
	work := &sorter{policy: policy, accounts: accounts, known: classify.NewKnown(msgs, policy, mine...), rows: map[string]*Row{}, habits: map[writer]habits{},
		checked: map[writer][]string{}, robots: map[writer]bool{}, own: map[string]bool{}, rules: map[string][]store.Rule{}, moved: map[string][]store.Rule{}}
	for _, address := range mine {
		work.own[strings.ToLower(address)] = address != ""
	}
	work.readMarks(marks)
	work.readRules(rules)
	work.readHabits(msgs)
	automatic := map[string][]*classify.Msg{}
	for _, msg := range msgs {
		if !work.place(msg) {
			automatic[msg.FromAddr] = append(automatic[msg.FromAddr], msg)
		}
	}
	for sender, mails := range automatic {
		work.patterns(sender, mails)
	}
	return work.result()
}

func (s *sorter) readMarks(marks []store.Mark) {
	for _, mark := range marks {
		from := writer{mark.Kind, mark.Sender}
		if mark.Mark == store.MarkChecked {
			s.checked[from] = append(s.checked[from], mark.Reason)
		} else {
			s.robots[from] = true
		}
	}
}

func (s *sorter) readRules(rules []store.Rule) {
	for _, rule := range rules {
		if group, ok := strings.CutPrefix(rule.Action, ToGroup); !ok {
			s.rules[rule.Sender] = append(s.rules[rule.Sender], rule)
		} else if !s.policy[group].Off {
			s.moved[rule.Sender] = append(s.moved[rule.Sender], rule)
		}
	}
	for _, rules := range s.moved {
		slices.SortStableFunc(rules, func(first, second store.Rule) int {
			return cmp.Compare(pattern.Fixed(strings.Fields(second.Pattern)), pattern.Fixed(strings.Fields(first.Pattern)))
		})
	}
}

func (s *sorter) readHabits(msgs []*classify.Msg) {
	for _, msg := range msgs {
		from := writerOf(msg)
		habit := s.habits[from]
		habit.mails++
		habit.answers = habit.answers || classify.Answered(msg)
		habit.human = habit.human || classify.Human(msg)
		s.habits[from] = habit
	}
}

func (s *sorter) row(group int, kind, sender, pat string) *Row {
	key := fmt.Sprintf("%d|%s|%s|%s", group, kind, sender, pat)
	if s.rows[key] == nil {
		s.rows[key] = &Row{Key: key, Group: group, Kind: kind, Sender: sender, Pattern: pat, Reasons: []string{},
			Counts: map[int64]int{}, Unread: map[int64]int{}, Starred: map[int64]int{}, Decisions: map[int64]Decision{}}
	}
	return s.rows[key]
}

// place finds the row of a mail. It is false for automatic mail, which needs the other mails of the sender.
func (s *sorter) place(msg *classify.Msg) bool {
	if s.banned(msg) {
		if !s.placeMoved(msg) {
			s.row(Patterned, "", msg.FromAddr, pattern.Rest).add(msg)
		}
		return true
	}
	// A check covers only the reasons that the user saw.
	why := slices.DeleteFunc(s.known.Suspicious(msg), func(reason string) bool { return slices.Contains(s.checked[writerOf(msg)], reason) })
	if len(why) > 0 {
		target := s.row(Suspicious, msg.Kind, msg.FromAddr, "")
		target.add(msg)
		target.because(why...)
		return true
	}
	if s.placeMoved(msg) {
		return true
	}
	kind := s.policy.Protected(msg)
	switch {
	case s.isMine(msg, kind):
		target := s.row(People, OwnMail, msg.FromAddr, "")
		target.Mine = true
		target.add(msg)
	case kind != "":
		s.protect(msg, kind)
	case s.policy.Person(msg, s.isRobot(msg)):
		s.row(People, msg.Kind, msg.FromAddr, "").add(msg)
	default:
		return false
	}
	return true
}

// banned is mail of a sender with "Spam always" for all. Security mail and protected groups are never spam.
func (s *sorter) banned(msg *classify.Msg) bool {
	if !slices.ContainsFunc(s.rules[msg.FromAddr], func(rule store.Rule) bool {
		return Bans(rule) && (rule.Account == 0 || rule.Account == msg.Account)
	}) {
		return false
	}
	if s.policy.Locked(msg) == classify.NameSecurity || s.policy.Protected(msg) != "" {
		return false
	}
	return !slices.ContainsFunc(s.rules[msg.FromAddr], func(rule store.Rule) bool { return !Wide(rule.Pattern) && matches(rule, msg) })
}

func matches(rule store.Rule, msg *classify.Msg) bool {
	return pattern.Match(strings.Fields(rule.Pattern), pattern.Parse(msg.Subject))
}

// placeMoved uses a pattern that the user moved to a group. This wins over the group of the sender.
func (s *sorter) placeMoved(msg *classify.Msg) bool {
	rules := s.moved[msg.FromAddr]
	i := slices.IndexFunc(rules, func(rule store.Rule) bool { return matches(rule, msg) })
	if i < 0 {
		return false
	}
	name := strings.TrimPrefix(rules[i].Action, ToGroup)
	if name == classify.NamePeople {
		s.row(People, msg.Kind, msg.FromAddr, rules[i].Pattern).add(msg)
		return true
	}
	target := s.row(Protected, msg.Kind, msg.FromAddr, rules[i].Pattern)
	target.add(msg)
	target.because(name)
	return true
}

// isMine is mail that the user wrote. In the inbox it can be a fake, so without a proof it stays in sight there.
func (s *sorter) isMine(msg *classify.Msg, protected string) bool {
	return s.own[strings.ToLower(msg.FromAddr)] && (msg.Folder != "" || (msg.AuthPass || msg.Kept) && protected == "")
}

// protect makes one row for each kind: a sign-in to a bank is Security, its payments are not.
func (s *sorter) protect(msg *classify.Msg, kind string) {
	target := s.row(Protected, msg.Kind, msg.FromAddr, "="+kind)
	target.Pattern = ""
	target.add(msg)
	target.because(kind)
	if reason := s.policy.Because(msg); reason != "" && len(target.Because) < maxBecause && !slices.Contains(target.Because, reason) {
		target.Because = append(target.Because, reason)
	}
}

// isRobot is mail that no person writes: it fits a rule, or a shop writes often and never answers.
func (s *sorter) isRobot(msg *classify.Msg) bool {
	from := writerOf(msg)
	habit := s.habits[from]
	if s.robots[from] || !habit.human || slices.ContainsFunc(s.rules[msg.FromAddr], func(rule store.Rule) bool { return matches(rule, msg) }) {
		return true
	}
	return habit.mails >= pattern.MinMessages && !habit.answers && classify.Service(msg.Sender())
}

// patterns groups the automatic mail of one sender by its subject.
func (s *sorter) patterns(sender string, mails []*classify.Msg) {
	put := func(pat string, msg *classify.Msg) { s.row(Patterned, "", sender, pat).add(msg) }
	hasOthers := slices.ContainsFunc(s.rules[sender], func(rule store.Rule) bool { return rule.Pattern == pattern.Others })
	left := s.putRuled(sender, mails, put)
	left = putClusters(left, put)
	// Newsletters have a new subject each time. They make one row, not a mix.
	if plain, rest := split(left); hasOthers || bulk(plain, len(left)) {
		left = rest
		for _, msg := range plain {
			put(pattern.Others, msg)
		}
	}
	// What is left can still share a text with a changing part of any length.
	if !hasOthers {
		left = putAll(left, pattern.Gaps(subjects(left)), put)
	}
	group := Leftover
	if len(left) == 1 {
		group = Single
	}
	for _, msg := range left {
		s.row(group, "", sender, "").add(msg)
	}
}

// putRuled uses the patterns of the rules. It returns the mails that fit none.
func (s *sorter) putRuled(sender string, mails []*classify.Msg, put func(string, *classify.Msg)) (left []*classify.Msg) {
	var templates [][]string
	for _, rule := range s.rules[sender] {
		if rule.Pattern != pattern.Others {
			templates = append(templates, strings.Fields(rule.Pattern))
		}
	}
	slices.SortStableFunc(templates, func(first, second []string) int { return cmp.Compare(pattern.Fixed(second), pattern.Fixed(first)) })
	for _, msg := range mails {
		words := pattern.Parse(msg.Subject)
		if i := slices.IndexFunc(templates, func(template []string) bool { return pattern.Match(template, words) }); i >= 0 {
			put(strings.Join(templates[i], " "), msg)
		} else {
			left = append(left, msg)
		}
	}
	return left
}

func subjects(mails []*classify.Msg) [][]string {
	var out [][]string
	for _, msg := range mails {
		out = append(out, pattern.Parse(msg.Subject))
	}
	return out
}

// putClusters finds new patterns. It returns the other mails, one cluster after the other.
func putClusters(mails []*classify.Msg, put func(string, *classify.Msg)) (left []*classify.Msg) {
	for _, cluster := range pattern.Group(subjects(mails)) {
		slices.Sort(cluster.Members)
		isPattern := len(cluster.Members) >= pattern.MinMessages && pattern.Fixed(cluster.Template) >= pattern.MinFixed
		for _, i := range cluster.Members {
			if isPattern {
				put(strings.Join(cluster.Template, " "), mails[i])
			} else {
				left = append(left, mails[i])
			}
		}
	}
	return left
}

func putAll(mails []*classify.Msg, clusters []pattern.Cluster, put func(string, *classify.Msg)) (left []*classify.Msg) {
	taken := map[int]bool{}
	for _, cluster := range clusters {
		for _, i := range cluster.Members {
			put(strings.Join(cluster.Template, " "), mails[i])
			taken[i] = true
		}
	}
	for i, msg := range mails {
		if !taken[i] {
			left = append(left, msg)
		}
	}
	return left
}

// result finishes the rows. The largest row of each group comes first.
func (s *sorter) result() []*Row {
	out := make([]*Row, 0, len(s.rows))
	for _, row := range s.rows {
		if row.Pattern != "" {
			row.Holes = holes(row.Pattern, row.Msgs)
		}
		if row.Group == Patterned {
			row.Lock(s.policy)
			s.decide(row)
		}
		out = append(out, row)
	}
	slices.SortFunc(out, func(first, second *Row) int {
		return cmp.Or(cmp.Compare(first.Group, second.Group), cmp.Compare(len(second.Msgs), len(first.Msgs)), cmp.Compare(first.Key, second.Key))
	})
	return out
}

// decide shows the rules of a row. A rule for one account wins over a rule for all accounts.
func (s *sorter) decide(row *Row) {
	for _, rule := range s.rules[row.Sender] {
		if rule.Pattern != row.Pattern {
			continue
		}
		for _, account := range s.accounts {
			if _, isSet := row.Decisions[account.ID]; rule.Account == account.ID || rule.Account == 0 && !isSet {
				row.Decisions[account.ID] = Decision{rule.Action, rule.ID, rule.Account == 0}
			}
		}
	}
}

// Machine treats a sender as automated, because patterns only work on such mail.
func Machine(sender string, msgs []*classify.Msg, policy classify.Policy) (classify.Policy, []store.Mark) {
	policy = maps.Clone(policy)
	if builtin := policy[classify.NamePeople]; slices.Contains(builtin.Also, sender) {
		builtin.Also = slices.DeleteFunc(slices.Clone(builtin.Also), func(entry string) bool { return entry == sender })
		policy[classify.NamePeople] = builtin
	}
	var marks []store.Mark
	for _, msg := range msgs {
		if msg.FromAddr == sender && policy.Person(msg, false) {
			marks = append(marks, store.Mark{Kind: msg.Kind, Sender: sender, Mark: store.MarkAutomated})
		}
	}
	return policy, marks
}
