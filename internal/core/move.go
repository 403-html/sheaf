package core

import (
	"cmp"
	"errors"
	"log"
	"slices"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

type Job struct {
	Title string
	Rule  string // the rule that asks for it, as in store.Used
	Msgs  []*classify.Msg
	All   bool // also starred mail, and mail without an id
	moved int  // the result
}

// mover moves the mails of some jobs in one account. Each step is in the undo log before it runs.
type mover struct {
	app         *Core
	account     store.Account
	session     *mailbox.Session
	jobs        []Job
	batches     []int64 // the undo entry of each job, 0 before its first move
	isAutomatic bool
	keepStars   bool
	to          int
	folder      string // the name of the target at the server
	doing       string // for the status line
	total, done int
}

// entry is a mail and the job that moves it.
type entry struct {
	msg *classify.Msg
	job int
}

// MoveTo is move, but ToFolder also needs the name of the folder.
func (c *Core) MoveTo(account store.Account, jobs []Job, automatic bool, to int, target string) (int, error) {
	policy, err := c.Store.Policy()
	if err != nil {
		return 0, err
	}
	work := &mover{app: c, account: account, jobs: jobs, batches: make([]int64, len(jobs)), isAutomatic: automatic, keepStars: policy.KeepStarred(), to: to}
	for i := range jobs {
		jobs[i].Msgs = slices.DeleteFunc(jobs[i].Msgs, func(msg *classify.Msg) bool { return !jobs[i].All && !Movable(msg, work.keepStars) })
		work.total += len(jobs[i].Msgs)
	}
	if work.total == 0 {
		return 0, nil
	}
	session, release, err := c.Lease(account)
	if err != nil {
		return 0, err
	}
	defer release()
	work.session = session
	if err := work.findTarget(target); err != nil {
		return 0, err
	}
	c.Rev.Add(1)
	defer func() {
		if err := c.Store.DropEmpty(account.ID); err != nil {
			log.Print("undo log: ", err) // an empty entry stays, and the mails are safe
		}
	}()
	for _, source := range work.sources() {
		if err := work.moveFrom(source); err != nil {
			return work.done, err
		}
	}
	return work.done, nil
}

func (m *mover) findTarget(target string) (err error) {
	switch m.to {
	case store.ToTrash:
		m.doing = "deleting"
		m.folder, err = m.session.TrashFolder()
	case store.ToSpam:
		m.doing = "moving to spam"
		m.folder, err = m.session.SpamFolder(m.account.Spam)
	case store.ToFolder:
		m.doing, m.folder = "moving", target
		err = m.session.Exists(target)
	default:
		m.doing = "archiving"
		m.folder, err = m.session.ArchiveFolder(m.account.Archive)
	}
	return err
}

// sources are the folders that the mails are in now. The inbox is first.
func (m *mover) sources() []string {
	var out []string
	for _, job := range m.jobs {
		for _, msg := range job.Msgs {
			if msg.Folder != m.folder && !slices.Contains(out, msg.Folder) {
				out = append(out, msg.Folder)
			}
		}
	}
	slices.Sort(out)
	return out
}

// moveFrom moves the mails of all jobs together. Each job has its own line in the undo log.
func (m *mover) moveFrom(source string) error {
	box, err := m.session.Folder(cmp.Or(source, mailbox.Inbox), false)
	if err != nil {
		return err
	}
	for chunk := range slices.Chunk(m.present(source, box), mailbox.Chunk) {
		m.app.Say("%s: %s %d of %d mails", m.account.Name, m.doing, m.done, m.total)
		if err := m.writeDown(chunk); err != nil {
			return err
		}
		if err := m.transfer(source, chunk); err != nil {
			return err
		}
	}
	return nil
}

// present checks each mail again, because the folder can change after the scan.
func (m *mover) present(source string, box *mailbox.Box) []entry {
	var out []entry
	taken := map[uint32]bool{}
	for i, job := range m.jobs {
		for _, msg := range job.Msgs {
			isHere := msg.Folder == source && msg.UIDValidity == box.Validity && box.All[msg.UID]
			if isHere && !taken[msg.UID] && (job.All || !(m.keepStars && box.Flagged[msg.UID])) {
				taken[msg.UID] = true
				out = append(out, entry{msg, i})
			}
		}
	}
	return out
}

// writeDown puts the next moves in the undo log.
func (m *mover) writeDown(chunk []entry) (err error) {
	for i, job := range m.jobs {
		var msgs []*classify.Msg
		for _, entry := range chunk {
			if entry.job == i {
				msgs = append(msgs, entry.msg)
			}
		}
		if len(msgs) == 0 {
			continue
		}
		if m.batches[i] == 0 {
			if m.batches[i], err = m.app.Store.NewBatch(m.account.ID, job.Title, job.Rule, m.isAutomatic, m.to); err != nil {
				return err
			}
		}
		if err := m.app.Store.LogPending(m.batches[i], m.account.ID, m.folder, msgs); err != nil {
			return err
		}
	}
	return nil
}

func (m *mover) transfer(source string, chunk []entry) error {
	var uids []uint32
	for _, entry := range chunk {
		uids = append(uids, entry.msg.UID)
	}
	validity, moved, moveErr := m.session.Transfer(uids, m.folder)
	// Ask the server what is left. If this fails, the next scan settles it.
	left, err := m.session.Folder(cmp.Or(source, mailbox.Inbox), false)
	if err != nil {
		return errors.Join(moveErr, err)
	}
	if err := m.app.Store.Settle(m.account.ID, store.Left{Folder: source, Validity: left.Validity, All: left.All, DestValidity: validity, Dest: moved}); err != nil {
		return errors.Join(moveErr, err)
	}
	for _, entry := range chunk {
		if !left.All[entry.msg.UID] {
			m.done++
			m.jobs[entry.job].moved++
		}
	}
	return moveErr
}
