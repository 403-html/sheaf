package moves

import (
	"cmp"
	"errors"
	"slices"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

// Undo puts one batch back where it came from. Rules skip these mails later.
func (m *Moves) Undo(batch int64) (restored, missing int, err error) {
	defer m.Begin()()
	return m.UndoStep(batch)
}

func (m *Moves) UndoStep(batch int64) (restored, missing int, err error) {
	id, moves, err := m.Store.BatchMoves(batch)
	if err != nil || len(moves) == 0 {
		return 0, 0, err
	}
	account, err := m.Account(id)
	if err != nil {
		return 0, 0, err
	}
	m.Say("%s: putting back %d mails", account.Name, len(moves))
	session, release, err := m.Lease(account)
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
	err = errors.Join(err, m.Store.MarkUndone(ids))
	release()
	err = errors.Join(err, m.Resync(account))
	return len(ids), missing, err
}

// ToInbox moves the selected mails from spam or another folder to the inbox.
func (m *Moves) ToInbox(ids []int64) (*core.Result, error) {
	defer m.Begin()()
	return m.ToInboxStep(ids)
}

func (m *Moves) ToInboxStep(ids []int64) (*core.Result, error) {
	sel, err := m.Pick(ids, func(item *core.Item) bool { return item.Group >= groups.Spam })
	if err != nil {
		return nil, err
	}
	var msgs []*classify.Msg
	for _, items := range sel {
		for _, item := range items {
			msgs = append(msgs, item.Msg)
		}
	}
	return m.rescue(msgs)
}

func (m *Moves) rescue(msgs []*classify.Msg) (*core.Result, error) {
	accounts, err := m.Store.Accounts()
	if err != nil {
		return nil, err
	}
	res := &core.Result{Errors: []string{}}
	for _, account := range accounts {
		var found []*classify.Msg
		for _, msg := range msgs {
			if msg.Account == account.ID {
				found = append(found, msg)
			}
		}
		if len(found) == 0 {
			continue
		}
		moved, err := m.rescueFrom(account, found)
		res.Restored += moved
		err = errors.Join(err, m.Resync(account))
		if err != nil {
			res.Errors = append(res.Errors, account.Name+": "+err.Error())
		}
	}
	return res, nil
}

func (m *Moves) rescueFrom(account store.Account, msgs []*classify.Msg) (int, error) {
	session, release, err := m.Lease(account)
	if err != nil {
		return 0, err
	}
	defer release()
	byFolder := map[string][]*classify.Msg{}
	for _, msg := range msgs {
		byFolder[msg.Folder] = append(byFolder[msg.Folder], msg)
	}
	moved := 0
	for folder, again := range byFolder {
		box, err := session.Folder(folder, false)
		if err != nil {
			return moved, err
		}
		var uids []uint32
		var ids []string
		for _, msg := range again {
			if msg.UIDValidity == box.Validity && box.All[msg.UID] {
				uids = append(uids, msg.UID)
				if msg.MessageID != "" {
					ids = append(ids, msg.MessageID)
				}
			}
		}
		if err := m.Store.Stay(account.ID, ids); err != nil {
			return moved, err
		}
		for chunk := range slices.Chunk(uids, mailbox.Chunk) {
			if err := session.ToInbox(chunk, folder); err != nil {
				return moved, err
			}
			moved += len(chunk)
		}
	}
	return moved, nil
}
