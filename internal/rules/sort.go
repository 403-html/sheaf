package rules

import (
	"errors"
	"slices"
	"strings"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/store"
)

// SetGroup moves a sender to another group: People, Patterns, Suspicious or a
// protected type. It changes the built-in rules, so the user can see it there.
func (r *Rules) SetGroup(sender, to string) error {
	defer r.Begin()()
	return r.setGroup(sender, to)
}

func (r *Rules) setGroup(sender, to string) error {
	msgs, err := r.from(sender)
	if err != nil {
		return err
	}
	policy, err := r.Store.Policy()
	if err != nil {
		return err
	}
	if to == classify.NameStarred || to != groups.ToPatterns && !policy.Has(to) {
		return errors.New("Unknown group")
	}
	if policy[to].Off {
		return errors.New(policy.Title(to) + " is off in Rules")
	}
	next := choice{sender, to, forget(policy, sender)}
	marks, err := r.decideMails(next, msgs)
	if err != nil {
		return err
	}
	if to == groups.ToPatterns {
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
		if err := r.Store.RemoveMark(kind, sender, mark); err != nil {
			return err
		}
	}
	if err := r.savePolicy(next.policy); err != nil {
		return err
	}
	return r.Store.AddMarks(marks)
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
func (r *Rules) decideMails(next choice, msgs []*classify.Msg) (marks []store.Mark, err error) {
	if next.to == classify.NameSuspicious {
		return nil, nil
	}
	accounts, accountsErr := r.Store.Accounts()
	inbox, inboxErr := r.Store.Messages(store.Inbox)
	if err := errors.Join(accountsErr, inboxErr); err != nil {
		return nil, err
	}
	known := classify.NewKnown(inbox, next.policy, groups.Addresses(accounts)...)
	for _, msg := range msgs {
		for _, why := range known.Suspicious(msg) {
			next.except(classify.NameSuspicious)
			marks = append(marks, store.Mark{Kind: msg.Kind, Sender: next.sender, Mark: store.MarkChecked, Reason: why})
		}
		for why := next.policy.Protected(msg); why != "" && why != next.to; why = next.policy.Protected(msg) {
			next.except(why)
		}
		// The user decided, so the lock goes too. Login codes stay locked.
		if next.to != groups.ToPatterns && next.to != classify.NamePeople {
			continue
		}
		for why := next.policy.Locked(msg); why != "" && why != classify.NameSecurity; why = next.policy.Locked(msg) {
			next.except(why)
		}
	}
	return marks, nil
}

// savePolicy checks all groups before it saves the first one.
func (r *Rules) savePolicy(policy classify.Policy) error {
	for _, name := range policy.Names() {
		builtin := policy[name]
		if err := builtin.Check(name); err != nil {
			return err
		}
	}
	for _, name := range policy.Names() {
		if err := r.Store.SetBuiltin(name, policy[name]); err != nil {
			return err
		}
	}
	return nil
}

func (r *Rules) from(sender string) ([]*classify.Msg, error) {
	msgs, err := r.Store.Messages(store.Inbox)
	if err != nil {
		return nil, err
	}
	msgs = slices.DeleteFunc(msgs, func(msg *classify.Msg) bool { return msg.FromAddr != sender })
	if len(msgs) == 0 || !strings.Contains(sender, "@") {
		return nil, errors.New("No mail from this address in the inbox")
	}
	return msgs, nil
}
