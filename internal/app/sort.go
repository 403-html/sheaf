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
	protected := !slices.Contains([]string{classify.NamePeople, toPatterns, classify.NameSuspicious}, to)
	if to == classify.NameStarred || to != toPatterns && !policy.Has(to) {
		return errors.New("Unknown group")
	}
	if policy[to].Off {
		return errors.New(policy.Title(to) + " is off in Rules")
	}
	// Forget earlier choices for this sender.
	next := classify.Policy{}
	for _, name := range policy.Names() {
		builtin := policy[name]
		other := func(entry string) bool { return entry == sender }
		builtin.Also = slices.DeleteFunc(slices.Clone(builtin.Also), other)
		builtin.Except = slices.DeleteFunc(slices.Clone(builtin.Except), other)
		next[name] = builtin
	}
	also := func(name string) {
		builtin := next[name]
		builtin.Also = append(builtin.Also, sender)
		next[name] = builtin
	}
	except := func(name string) {
		if builtin := next[name]; !slices.Contains(builtin.Except, sender) {
			builtin.Except = append(builtin.Except, sender)
			next[name] = builtin
		}
	}
	var marks []store.Mark
	kinds := map[string]bool{}
	accounts, err := a.st.Accounts()
	if err != nil {
		return err
	}
	inbox, err := a.st.Messages(store.Inbox)
	if err != nil {
		return err
	}
	known := classify.NewKnown(inbox, next, addresses(accounts)...)
	for _, msg := range msgs {
		kinds[msg.Kind] = true
		if to == classify.NameSuspicious {
			continue
		}
		for _, why := range known.Suspicious(msg) {
			except(classify.NameSuspicious)
			marks = append(marks, store.Mark{Kind: msg.Kind, Sender: sender, Mark: store.MarkChecked, Reason: why})
		}
		for why := next.Protected(msg); why != "" && why != to; why = next.Protected(msg) {
			except(why)
		}
		// The user decided, so the lock goes too. Login codes stay locked.
		if to == toPatterns || to == classify.NamePeople {
			for why := next.Locked(msg); why != "" && why != classify.NameSecurity; why = next.Locked(msg) {
				except(why)
			}
		}
	}
	switch {
	case to == toPatterns:
		except(classify.NamePeople)
	case to == classify.NameSuspicious || to == classify.NamePeople || protected:
		also(to)
	}
	for kind := range kinds {
		mark := store.MarkAutomated
		if to == classify.NameSuspicious {
			mark = store.MarkChecked
		}
		if err := a.st.RemoveMark(kind, sender, mark); err != nil {
			return err
		}
	}
	for _, name := range policy.Names() {
		builtin := next[name]
		if err := builtin.Check(name); err != nil {
			return err
		}
	}
	for _, name := range policy.Names() {
		if err := a.st.SetBuiltin(name, next[name]); err != nil {
			return err
		}
	}
	return a.st.AddMarks(marks)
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
		if account != 0 && msg.Account != account {
			continue
		}
		preview.Total++
		why := policy.Locked(msg)
		hit := why == "" && pattern.Match(preview.Words, pattern.Parse(msg.Subject))
		if hit || pat == pattern.Rest && why != classify.NameSecurity && policy.Protected(msg) == "" {
			preview.Spam++
		}
		if !hit && len(preview.Stay) < 4 && !slices.Contains(preview.Stay, msg.Subject) {
			preview.Stay = append(preview.Stay, msg.Subject)
		}
		if hit {
			preview.Count++
			if len(preview.Examples) < 6 && !slices.Contains(preview.Examples, msg.Subject) {
				preview.Examples = append(preview.Examples, msg.Subject)
			}
		}
	}
	return preview, nil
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
	msgs, err := a.from(sender)
	if err != nil {
		return nil, err
	}
	words := strings.Fields(pat)
	if err := pattern.Valid(words); err != nil {
		return nil, err
	}
	if action != store.DoArchive && action != store.DoKeep && action != store.DoSpam {
		return nil, errors.New("Unknown action")
	}
	if action == store.DoSpam && pat == pattern.Rest {
		if err := a.checkBan(sender); err != nil {
			return nil, err
		}
	}
	if account != 0 {
		if _, err := a.account(account); err != nil {
			return nil, err
		}
	}
	// Patterns only work on mail from machines.
	policy, err := a.st.Policy()
	if err != nil {
		return nil, err
	}
	if err := a.automate(sender, msgs, policy); err != nil {
		return nil, err
	}
	pat = strings.Join(words, " ")
	if err := a.st.SetRule(store.Rule{Account: account, Sender: sender, Pattern: pat, Action: action}); err != nil {
		return nil, err
	}
	if err := a.tidyRules(); err != nil {
		return nil, err
	}
	a.index.drop()
	res := &Result{Errors: []string{}}
	if to := map[string]int{store.DoArchive: store.ToArchive, store.DoSpam: store.ToSpam}; action != store.DoKeep {
		if rows, accounts, _, err := a.rows(); err != nil {
			return nil, err
		} else if i := slices.IndexFunc(rows, func(row *Row) bool { return row.Group == Patterned && row.Sender == sender && row.Pattern == pat }); i >= 0 {
			jobs := map[int64][]job{}
			for id, todo := range a.rowJobs(res, rows[i], accounts, ask{account, true, to[action]}) {
				jobs[id] = []job{todo}
			}
			a.moveJobs(accounts, jobs, to[action], func(int64, int) *Result { return res })
		}
	}
	return res, nil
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
