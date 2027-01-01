package app

import (
	"errors"
	"slices"
	"strings"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/store"
)

// ---- corrections by hand ----

// SetGroup moves a sender to another group: People, Patterns, Suspicious or a
// protected type. It changes the built-in rules, so the user can see it there.
func (a *App) SetGroup(sender, to string) error {
	defer a.begin()()
	return a.setGroup(sender, to)
}

func (a *App) setGroup(sender, to string) error {
	msgs, err := a.from(sender)
	if err != nil {
		return err
	}
	policy, err := a.st.Policy()
	if err != nil {
		return err
	}
	if to == classify.NameStarred || to != toPatterns && !policy.Has(to) {
		return errors.New("Unknown group")
	}
	if policy[to].Off {
		return errors.New(policy.Title(to) + " is off in Rules")
	}
	next := choice{sender, to, forget(policy, sender)}
	marks, err := a.decideMails(next, msgs)
	if err != nil {
		return err
	}
	if to == toPatterns {
		next.except(classify.NamePeople)
	} else {
		next.also(to)
	}
	mark := store.MarkAutomated
	if to == classify.NameSuspicious {
		mark = store.MarkChecked
	}
	kinds := map[string]bool{}
	for _, msg := range msgs {
		kinds[msg.Kind] = true
	}
	for kind := range kinds {
		if err := a.st.RemoveMark(kind, sender, mark); err != nil {
			return err
		}
	}
	if err := a.savePolicy(next.policy); err != nil {
		return err
	}
	return a.st.AddMarks(marks)
}

// choice is the group that the user wants for a sender, and the lists of all groups after it.
type choice struct {
	sender, to string
	policy     classify.Policy
}

func (c choice) also(name string) {
	builtin := c.policy[name]
	builtin.Also = append(builtin.Also, c.sender)
	c.policy[name] = builtin
}

func (c choice) except(name string) {
	if builtin := c.policy[name]; !slices.Contains(builtin.Except, c.sender) {
		builtin.Except = append(builtin.Except, c.sender)
		c.policy[name] = builtin
	}
}

// forget copies the groups without the earlier choices for this sender.
func forget(policy classify.Policy, sender string) classify.Policy {
	next := classify.Policy{}
	isSender := func(entry string) bool { return entry == sender }
	for _, name := range policy.Names() {
		builtin := policy[name]
		builtin.Also = slices.DeleteFunc(slices.Clone(builtin.Also), isSender)
		builtin.Except = slices.DeleteFunc(slices.Clone(builtin.Except), isSender)
		next[name] = builtin
	}
	return next
}

// decideMails takes the mails of the sender out of each group that wins over the chosen one.
func (a *App) decideMails(next choice, msgs []*classify.Msg) (marks []store.Mark, err error) {
	if next.to == classify.NameSuspicious {
		return nil, nil
	}
	accounts, accountsErr := a.st.Accounts()
	inbox, inboxErr := a.st.Messages(store.Inbox)
	if err := errors.Join(accountsErr, inboxErr); err != nil {
		return nil, err
	}
	known := classify.NewKnown(inbox, next.policy, addresses(accounts)...)
	for _, msg := range msgs {
		for _, why := range known.Suspicious(msg) {
			next.except(classify.NameSuspicious)
			marks = append(marks, store.Mark{Kind: msg.Kind, Sender: next.sender, Mark: store.MarkChecked, Reason: why})
		}
		for why := next.policy.Protected(msg); why != "" && why != next.to; why = next.policy.Protected(msg) {
			next.except(why)
		}
		// The user decided, so the lock goes too. Login codes stay locked.
		if next.to != toPatterns && next.to != classify.NamePeople {
			continue
		}
		for why := next.policy.Locked(msg); why != "" && why != classify.NameSecurity; why = next.policy.Locked(msg) {
			next.except(why)
		}
	}
	return marks, nil
}

// savePolicy checks all groups before it saves the first one.
func (a *App) savePolicy(policy classify.Policy) error {
	for _, name := range policy.Names() {
		builtin := policy[name]
		if err := builtin.Check(name); err != nil {
			return err
		}
	}
	for _, name := range policy.Names() {
		if err := a.st.SetBuiltin(name, policy[name]); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) from(sender string) ([]*classify.Msg, error) {
	msgs, err := a.st.Messages(store.Inbox)
	if err != nil {
		return nil, err
	}
	msgs = slices.DeleteFunc(msgs, func(msg *classify.Msg) bool { return msg.FromAddr != sender })
	if len(msgs) == 0 || !strings.Contains(sender, "@") {
		return nil, errors.New("No mail from this address in the inbox")
	}
	return msgs, nil
}

// Preview has the words of a subject, and the mails that a pattern finds.
type Preview struct {
	Words    []string       `json:"words"`
	Holes    []pattern.Hole `json:"holes"`
	Count    int            `json:"count"`
	Total    int            `json:"total"`
	Examples []string       `json:"examples"`
	Value    string         `json:"value"` // who a spam rule takes
	Spam     int            `json:"spam"`  // what "Spam always" takes with this pattern
	Stay     []string       `json:"stay"`  // some mails that a pattern for all leaves out
}

// maxFits and maxStay are the numbers of subjects that the preview shows.
const (
	maxFits = 6
	maxStay = 4
)

// PreviewPattern returns the words of the subject if there is no pattern yet.
func (a *App) PreviewPattern(sender, subject, pat string, account int64) (*Preview, error) {
	msgs, err := a.from(sender)
	if err != nil {
		return nil, err
	}
	preview := &Preview{Words: strings.Fields(pat), Examples: []string{}, Stay: []string{}}
	if pat == "" {
		preview.Words = pattern.Parse(subject)
		preview.Holes = pattern.Holes(preview.Words, []string{subject})
	}
	policy, err := a.st.Policy()
	if err != nil {
		return nil, err
	}
	for _, msg := range msgs {
		if account == 0 || msg.Account == account {
			preview.count(msg, policy, pat == pattern.Rest)
		}
	}
	return preview, nil
}

func (p *Preview) count(msg *classify.Msg, policy classify.Policy, isWhole bool) {
	p.Total++
	why := policy.Locked(msg)
	fits := why == "" && pattern.Match(p.Words, pattern.Parse(msg.Subject))
	if fits || isWhole && why != classify.NameSecurity && policy.Protected(msg) == "" {
		p.Spam++
	}
	if !fits {
		p.Stay = addNew(p.Stay, msg.Subject, maxStay)
		return
	}
	p.Count++
	p.Examples = addNew(p.Examples, msg.Subject, maxFits)
}

func addNew(list []string, entry string, most int) []string {
	if len(list) >= most || slices.Contains(list, entry) {
		return list
	}
	return append(list, entry)
}

// toGroup starts the action of a rule that moves a pattern to a group.
const (
	toGroup    = "group:"
	toPatterns = "Patterns" // not a protected group: the app sorts the mail itself
)

func (a *App) checkGroup(to string) error {
	policy, err := a.st.Policy()
	if err != nil {
		return err
	}
	if to == classify.NameStarred || to == classify.NameSuspicious || !policy.Has(to) {
		return errors.New("Unknown group")
	}
	if policy[to].Off {
		return errors.New(policy.Title(to) + " is off in Rules")
	}
	return nil
}

// SetPatternGroup moves one pattern of a sender, not all its mail. "Patterns" puts it back.
func (a *App) SetPatternGroup(sender, pat, to string) error {
	defer a.begin()()
	return a.setPatternGroup(sender, pat, to)
}

func (a *App) setPatternGroup(sender, pat, to string) error {
	// "All other mail" has no words of its own, so the whole sender moves.
	if pat == "" || pat == pattern.Others {
		return a.setGroup(sender, to)
	}
	if _, err := a.from(sender); err != nil {
		return err
	}
	words := strings.Fields(pat)
	if err := pattern.Valid(words); err != nil {
		return err
	}
	pat = strings.Join(words, " ")
	if to == toPatterns {
		rules, err := a.st.Rules()
		if err != nil {
			return err
		}
		for _, rule := range rules {
			if rule.Sender == sender && rule.Pattern == pat && strings.HasPrefix(rule.Action, toGroup) {
				if err := a.st.DeleteRule(rule.ID); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := a.checkGroup(to); err != nil {
		return err
	}
	// It replaces an archive rule for the same pattern.
	return a.st.SetRule(store.Rule{Sender: sender, Pattern: pat, Action: toGroup + to})
}

// MakePattern saves a pattern by hand, and archives the mails if asked.
func (a *App) MakePattern(sender, pat, action string, account int64) (*Result, error) {
	defer a.begin()()
	rule := store.Rule{Account: account, Sender: sender, Pattern: strings.Join(strings.Fields(pat), " "), Action: action}
	msgs, err := a.from(sender)
	if err != nil {
		return nil, err
	}
	if err := a.checkPattern(rule); err != nil {
		return nil, err
	}
	// Patterns only work on mail from machines.
	policy, err := a.st.Policy()
	if err != nil {
		return nil, err
	}
	if err := a.automate(sender, msgs, policy); err != nil {
		return nil, err
	}
	if err := a.st.SetRule(rule); err != nil {
		return nil, err
	}
	if err := a.tidyRules(); err != nil {
		return nil, err
	}
	a.index.drop()
	res := &Result{Errors: []string{}}
	to, moves := map[string]int{store.DoArchive: store.ToArchive, store.DoSpam: store.ToSpam}[action]
	if !moves {
		return res, nil
	}
	rows, accounts, _, err := a.rows()
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(rows, func(row *Row) bool {
		return row.Group == Patterned && row.Sender == sender && row.Pattern == rule.Pattern
	})
	if i < 0 {
		return res, nil
	}
	jobs := map[int64][]job{}
	for id, todo := range a.rowJobs(res, rows[i], accounts, ask{account, true, to}) {
		jobs[id] = []job{todo}
	}
	a.moveJobs(accounts, jobs, to, func(int64, int) *Result { return res })
	return res, nil
}

func (a *App) checkPattern(rule store.Rule) error {
	if err := pattern.Valid(strings.Fields(rule.Pattern)); err != nil {
		return err
	}
	if rule.Action != store.DoArchive && rule.Action != store.DoKeep && rule.Action != store.DoSpam {
		return errors.New("Unknown action")
	}
	if bans(rule) {
		if err := a.checkBan(rule.Sender); err != nil {
			return err
		}
	}
	if rule.Account == 0 {
		return nil
	}
	_, err := a.account(rule.Account)
	return err
}

// SpamMails moves the selected mails to the spam folder of their account.
func (a *App) SpamMails(ids []int64) (*Result, error) { return a.moveMails(ids, store.ToSpam) }

// MoveSuspicious moves the whole Suspicious group to spam or trash.
func (a *App) MoveSuspicious(account int64, to int) (*Result, error) {
	index, err := a.indexed()
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, item := range index.items {
		if item.Group == Suspicious && (account == 0 || item.Account == account) {
			ids = append(ids, item.ID)
		}
	}
	return a.moveMails(ids, to)
}
