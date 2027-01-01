package core

import (
	"errors"
	"fmt"
	"slices"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

// Secrets keeps passwords outside of the database.
type Secrets interface {
	Get(account string) (string, error)
	Set(account, password string) error
	Delete(account string) error
}

var (
	ErrStale = errors.New("The list changed in the meantime. Try again")
	ErrLater = errors.New("The rule is saved. The mails move at the next scan")
)

// Begin waits for the running task, then blocks others.
func (c *Core) Begin() func() {
	c.Working.Lock()
	return func() { c.Rev.Add(1); c.End() }
}

func (c *Core) End() { c.progress.Store(""); c.Lists.Drop(); c.Working.Unlock() }

func (c *Core) Progress() string { return c.progress.Load().(string) }

func (c *Core) Say(format string, values ...any) { c.progress.Store(fmt.Sprintf(format, values...)) }

// Unlock saves that the user decided about this row. Login codes stay locked.
func (c *Core) Unlock(row *groups.Row) error {
	policy, err := c.Store.Policy()
	if err != nil {
		return err
	}
	changed := map[string]bool{}
	for _, msg := range row.Msgs {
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
		if err := c.Store.SetBuiltin(name, policy[name]); err != nil {
			return err
		}
	}
	row.Guarded, row.Locked, row.Locks, row.LockedBy = nil, 0, nil, nil
	row.Lock(policy)
	return nil
}

func (c *Core) Rows() ([]*groups.Row, []store.Account, []store.Rule, error) { return c.RowsWith(nil) }

// RowsWith shows the groups as they are after a change of one rule.
func (c *Core) RowsWith(change *store.Rule) ([]*groups.Row, []store.Account, []store.Rule, error) {
	acc, accErr := c.Store.Accounts()
	msgs, msgsErr := c.Store.Messages(store.Inbox)
	spam, spamErr := c.Store.Messages(store.Spam)
	rules, rulesErr := c.Store.Rules()
	marks, marksErr := c.Store.Marks()
	policy, policyErr := c.Store.Policy()
	sent, sentErr := c.Store.SentToSpam()
	if err := errors.Join(accErr, msgsErr, rulesErr, marksErr, spamErr, policyErr, sentErr); err != nil {
		return nil, nil, nil, err
	}
	for _, account := range acc {
		moved, err := c.Store.MovedTo(account.ID, mailbox.Inbox)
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
		if rule.ID == DraftID {
			protection, more := groups.Machine(rule.Sender, msgs, policy)
			policy, marks = protection, append(marks, more...)
		}
	}
	return append(groups.Build(msgs, rules, marks, acc, policy), groups.SpamRows(spam, msgs, groups.OurSpam(rules, sent), policy, acc)...), acc, rules, nil
}

func (c *Core) open(account store.Account) (*mailbox.Session, error) {
	password, err := c.Secrets.Get(SecretKey(account))
	if err != nil {
		return nil, fmt.Errorf("cannot read the saved password: %w", err)
	}
	return c.Dial(account, password)
}

func (c *Core) Dial(account store.Account, password string) (*mailbox.Session, error) {
	return mailbox.Open(c.Config(account, password))
}

func (c *Core) Config(account store.Account, password string) mailbox.Config {
	sec := account.Security
	if c.Insecure {
		sec = "insecure"
	}
	return mailbox.Config{Host: account.Host, Port: account.Port, Security: sec, Username: account.Username, Password: password}
}

func SecretKey(account store.Account) string { return account.Username + "@" + account.Host }

func (c *Core) Account(id int64) (store.Account, error) {
	all, err := c.Store.Accounts()
	for _, account := range all {
		if account.ID == id {
			return account, nil
		}
	}
	return store.Account{}, errors.Join(err, errors.New("unknown account"))
}

const MaxSteps = 500

const DraftID = -1 // a rule that is not saved yet

var ErrFolder = errors.New("Choose a folder of this account")

func (c *Core) CheckGroup(to string) error {
	policy, err := c.Store.Policy()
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
