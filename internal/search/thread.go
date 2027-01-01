package search

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"time"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

const (
	maxThread = 12 // mails of a thread that the server looks for
)

// A strange sender can write any id. A short one would match other mail.
var mailID = regexp.MustCompile(`[^\s<>"\\\\]{4,200}@[^\s<>"\\\\]{2,200}`)

const threadTime = 25 * time.Second // for one folder

// related stops when the user opens another mail, or when the server is too slow.
func (f *Finder) related(ctx context.Context, acct int64, folder string, ids []string, msgs *[]*classify.Msg) error {
	return f.threadUse(ctx, acct, func(session *mailbox.Session) (err error) {
		*msgs, err = session.Related(folder, ids)
		return
	})
}

// threadUse runs a search that can be slow. It stops at the time limit, or when the user leaves.
func (f *Finder) threadUse(ctx context.Context, acct int64, work func(*mailbox.Session) error) error {
	f.Threads.Mu.Lock()
	defer f.Threads.Mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	slow, cancel := context.WithTimeout(ctx, threadTime)
	defer cancel()
	err := f.UseOf(&f.Threads, acct, func(session *mailbox.Session) (err error) {
		if slow.Err() != nil {
			return mailbox.ErrGone // no new try
		}
		defer context.AfterFunc(slow, session.Cut)()
		return work(session)
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil && slow.Err() != nil {
		return slow.Err()
	}
	return err
}

// Thread finds the other mails of a conversation, also the ones that the user sent.
// The oldest mail is first. The list is empty if there is only this mail.
func (f *Finder) Thread(ctx context.Context, id int64) ([]*core.Item, error) {
	item, body, err := f.Read(id)
	if err != nil {
		return nil, err
	}
	ids := threadIDs(item, body)
	if len(ids) == 0 {
		return []*core.Item{}, nil
	}
	account, err := f.Account(item.Account)
	if err != nil {
		return nil, err
	}
	index, err := f.Indexed()
	if err != nil {
		return nil, err
	}
	find := &threadFinder{app: f, account: account, index: index, sent: core.RoleFolder(account, mailbox.RoleSent), have: map[string]bool{}}
	folders := []string{core.FolderOf(item), mailbox.Inbox, find.sent, cmp.Or(account.Archive, core.RoleFolder(account, mailbox.RoleArchive))}
	for i, folder := range folders {
		if folder == "" || slices.Contains(folders[:i], folder) {
			continue
		}
		if ctx.Err() != nil {
			return nil, ctx.Err() // the user opened another mail
		}
		var msgs []*classify.Msg
		if err := f.related(ctx, account.ID, folder, ids, &msgs); errors.Is(err, context.DeadlineExceeded) {
			continue // the other folders can still answer
		} else if err != nil {
			return nil, err
		}
		find.add(folder, msgs)
	}
	if len(find.out) < 2 {
		return []*core.Item{}, nil
	}
	slices.SortStableFunc(find.out, func(first, second *core.Item) int { return cmp.Compare(first.Date, second.Date) })
	return find.out, nil
}

// threadIDs are the ids of the conversation. There are none if the mail looks bad, or comes from a machine that names none.
func threadIDs(item *core.Item, body *mailbox.Body) []string {
	if item.Group == groups.Spam || item.Group == groups.Suspicious || item.Warn != "" {
		return nil
	}
	ids := mailID.FindAllString(body.References+" "+body.InReplyTo, -1)
	isMachine := item.Group == groups.Patterned || item.Group == groups.Leftover || item.Group == groups.Single
	if isMachine && len(ids) == 0 {
		return nil
	}
	if own := mailID.FindString(body.MessageID); own != "" {
		ids = append(ids, own)
	}
	if len(ids) > maxThread {
		ids = append(ids[:1:1], ids[len(ids)-maxThread+1:]...)
	}
	return ids
}

// threadFinder collects the mails of a conversation from several folders.
type threadFinder struct {
	app     *Finder
	account store.Account
	index   *core.Index
	sent    string
	have    map[string]bool // Gmail shows one mail in more than one folder
	out     []*core.Item
}

func (t *threadFinder) add(folder string, msgs []*classify.Msg) {
	role := ""
	if folder == t.sent {
		role = mailbox.RoleSent
	}
	for _, msg := range msgs {
		if msg.MessageID != "" && t.have[msg.MessageID] {
			continue
		}
		t.have[msg.MessageID] = true
		i := slices.IndexFunc(t.index.Items, func(item *core.Item) bool {
			return item.Account == t.account.ID && item.Group != groups.Spam && core.FolderOf(item) == folder && item.Msg.UID == msg.UID && item.Msg.UIDValidity == msg.UIDValidity
		})
		if i >= 0 {
			t.out = append(t.out, t.index.Items[i])
		} else {
			t.out = append(t.out, t.app.LiveItem(t.index, t.account, role, msg))
		}
	}
}
