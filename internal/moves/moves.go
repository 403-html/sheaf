package moves

import (
	"errors"
	"slices"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

type Request struct {
	Rev     int64  `json:"rev"`
	Key     string `json:"key"`
	Account int64  `json:"account"` // 0 means all accounts
	Action  string `json:"action"`
	Seen    int    `json:"-"` // mails in the row when the user clicked, or -1
}

// Decide runs one button click. A click on an old list has no effect.
func (m *Moves) Decide(request Request) (*core.Result, error) {
	defer m.Begin()()
	if request.Rev != m.Rev.Load() {
		return nil, core.ErrStale
	}
	request.Seen = -1
	return m.DecideStep(request)
}

// DecideStep refuses a row that has more mails than the user saw. -1 skips this check.
func (m *Moves) DecideStep(request Request) (*core.Result, error) {
	results, errs := m.DecideSteps([]Request{request})
	return results[0], errs[0]
}

const (
	once   = "once"
	always = "always"
)

// Target tells where the mails of an action go. Without one, the action moves no mail or brings it back.
func Target(action string) (to int, ok bool) {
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

// DecideSteps does decisions for several rows. All moves must have the same target, so they go together.
func (m *Moves) DecideSteps(steps []Request) ([]*core.Result, []error) {
	out, errs := make([]*core.Result, len(steps)), make([]error, len(steps))
	rows, accounts, _, err := m.Rows()
	if err != nil {
		for i := range errs {
			errs[i] = err
		}
		return out, errs
	}
	jobs, owner := map[int64][]core.Job{}, map[int64][]int{}
	to := 0
	for i, step := range steps {
		row, err := m.decidable(rows, step)
		if err != nil {
			errs[i] = err
			continue
		}
		dest, moves := Target(step.Action)
		if !moves {
			out[i], errs[i] = m.mark(row, step)
			continue
		}
		to = dest
		out[i] = &core.Result{Errors: []string{}}
		if step.Action == always {
			if !groups.Wide(row.Pattern) {
				if errs[i] = m.Unlock(row); errs[i] != nil {
					continue
				}
			}
			if errs[i] = m.Store.SetRule(store.Rule{Account: step.Account, Sender: row.Sender, Pattern: row.Pattern, Action: store.DoArchive}); errs[i] != nil {
				continue
			}
		}
		for id, job := range m.RowJobs(out[i], row, accounts, core.Ask{Account: step.Account, Rule: step.Action == always, To: to}) {
			jobs[id], owner[id] = append(jobs[id], job), append(owner[id], i)
		}
	}
	m.MoveJobs(accounts, jobs, to, func(account int64, index int) *core.Result { return out[owner[account][index]] })
	return out, errs
}

// decidable finds the row of a decision, as the user saw it.
func (m *Moves) decidable(rows []*groups.Row, step Request) (*groups.Row, error) {
	i := slices.IndexFunc(rows, func(row *groups.Row) bool { return row.Key == step.Key })
	if i < 0 {
		return nil, core.ErrStale
	}
	found, seen := rows[i], step.Seen
	if seen >= 0 {
		for _, msg := range found.Msgs {
			if step.Account == 0 || step.Account == msg.Account {
				seen--
			}
		}
		if seen < 0 {
			return nil, core.ErrStale
		}
	}
	if step.Account != 0 {
		if _, err := m.Account(step.Account); err != nil {
			return nil, err
		}
	}
	allowed := map[int][]string{
		groups.Suspicious: {store.MarkChecked, store.DoTrash, store.DoSpam}, groups.Protected: {once}, groups.Patterned: {always, store.DoKeep, once}, groups.Leftover: {once}, groups.Single: {once}, groups.People: {once, store.MarkAutomated}, groups.Spam: {"inbox", store.DoTrash},
	}
	if !slices.Contains(allowed[found.Group], step.Action) {
		return nil, errors.New("this group does not allow that action")
	}
	return found, nil
}

// mark does the decisions that move no mail to another folder of the list.
func (m *Moves) mark(row *groups.Row, step Request) (*core.Result, error) {
	res := &core.Result{Errors: []string{}}
	switch step.Action {
	case store.MarkChecked:
		var marks []store.Mark
		for _, why := range row.Reasons {
			marks = append(marks, store.Mark{Kind: row.Kind, Sender: row.Sender, Mark: store.MarkChecked, Reason: why})
		}
		return res, m.Store.AddMarks(marks)
	case store.MarkAutomated:
		return res, m.Store.AddMarks([]store.Mark{{Kind: row.Kind, Sender: row.Sender, Mark: store.MarkAutomated}})
	case store.DoKeep:
		return res, m.Store.SetRule(store.Rule{Account: step.Account, Sender: row.Sender, Pattern: row.Pattern, Action: store.DoKeep})
	}
	return m.rescue(slices.DeleteFunc(slices.Clone(row.Msgs), func(msg *classify.Msg) bool { return step.Account != 0 && msg.Account != step.Account }))
}

// SetFlag changes the star or the read state of the selected mails.
func (m *Moves) SetFlag(ids []int64, seen, isOn bool) error {
	sel, err := m.Pick(ids, func(item *core.Item) bool { return item.Group != groups.Spam })
	if err != nil {
		return err
	}
	m.Reader.Mu.Lock()
	defer m.Reader.Mu.Unlock()
	defer m.Lists.Drop()
	for acct, items := range sel {
		type box struct {
			folder string
			valid  uint32
			live   bool
		}
		byBox := map[box][]*core.Item{}
		for _, item := range items {
			place := box{core.FolderOf(item), item.Msg.UIDValidity, item.ID > core.LiveBase}
			byBox[place] = append(byBox[place], item)
		}
		for box, items := range byBox {
			for group := range slices.Chunk(items, mailbox.Chunk) {
				var uids []uint32
				var done []int64
				for _, item := range group {
					uids, done = append(uids, item.Msg.UID), append(done, item.ID)
				}
				if err := m.Use(acct, func(session *mailbox.Session) error { return session.SetFlag(box.folder, box.valid, uids, seen, isOn) }); err != nil {
					return err
				}
				if done[0] > core.LiveBase {
					m.Live.Flag(done, seen, isOn)
					continue
				}
				if err := m.Store.SetFlag(done, seen, isOn); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// ArchiveMails moves the selected mails. Suspicious mails stay.
func (m *Moves) ArchiveMails(ids []int64) (*core.Result, error) {
	return m.moveMails(ids, store.ToArchive)
}

// DeleteMails moves the selected inbox or spam mails to the trash.
func (m *Moves) DeleteMails(ids []int64) (*core.Result, error) {
	return m.moveMails(ids, store.ToTrash)
}

func (m *Moves) moveMails(ids []int64, to int) (*core.Result, error) {
	defer m.Begin()()
	return m.MoveStep(ids, to)
}

func (m *Moves) MoveStep(ids []int64, to int) (*core.Result, error) {
	sel, err := m.Pick(ids, func(item *core.Item) bool {
		return item.Group < groups.Spam || item.Group == groups.Spam && to == store.ToTrash
	})
	if err != nil {
		return nil, err
	}
	accounts, err := m.Store.Accounts()
	if err != nil {
		return nil, err
	}
	res := &core.Result{Errors: []string{}}
	for _, account := range accounts {
		var picked core.Job
		senders := map[string]bool{}
		for _, item := range sel[account.ID] {
			if to != store.ToArchive || item.Group != groups.Suspicious {
				picked.Msgs = append(picked.Msgs, item.Msg)
				senders[item.Addr] = true
				picked.Title = item.Addr + ": " + item.Subject
			}
		}
		if len(picked.Msgs) > 1 {
			picked.Title = "Selected mails"
			if len(senders) == 1 {
				picked.Title = sel[account.ID][0].Addr
			}
		}
		moved, err := m.Move(account, []core.Job{picked}, false, to)
		res.Skipped -= moved
		res.Count(to, moved)
		if err != nil {
			res.Errors = append(res.Errors, account.Name+": "+err.Error())
		}
	}
	res.Skipped += len(ids)
	return res, nil
}

// SpamMails moves the selected mails to the spam folder of their account.
func (m *Moves) SpamMails(ids []int64) (*core.Result, error) { return m.moveMails(ids, store.ToSpam) }

// MoveSuspicious moves the whole Suspicious group to spam or trash.
func (m *Moves) MoveSuspicious(account int64, to int) (*core.Result, error) {
	index, err := m.Indexed()
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, item := range index.Items {
		if item.Group == groups.Suspicious && (account == 0 || item.Account == account) {
			ids = append(ids, item.ID)
		}
	}
	return m.moveMails(ids, to)
}
