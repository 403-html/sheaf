package app

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"time"

	"github.com/403-html/sheaf/internal/classify"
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
func (a *App) related(ctx context.Context, acct int64, folder string, ids []string, msgs *[]*classify.Msg) error {
	return a.threadUse(ctx, acct, func(session *mailbox.Session) (err error) {
		*msgs, err = session.Related(folder, ids)
		return
	})
}

// threadUse runs a search that can be slow. It stops at the time limit, or when the user leaves.
func (a *App) threadUse(ctx context.Context, acct int64, work func(*mailbox.Session) error) error {
	a.threads.mu.Lock()
	defer a.threads.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	slow, cancel := context.WithTimeout(ctx, threadTime)
	defer cancel()
	err := a.useOf(&a.threads, acct, func(session *mailbox.Session) (err error) {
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
func (a *App) Thread(ctx context.Context, id int64) ([]*Item, error) {
	item, body, err := a.Read(id)
	if err != nil {
		return nil, err
	}
	ids := threadIDs(item, body)
	if len(ids) == 0 {
		return []*Item{}, nil
	}
	account, err := a.account(item.Account)
	if err != nil {
		return nil, err
	}
	index, err := a.indexed()
	if err != nil {
		return nil, err
	}
	find := &threadFinder{app: a, account: account, index: index, sent: roleFolder(account, mailbox.RoleSent), have: map[string]bool{}}
	folders := []string{folderOf(item), mailbox.Inbox, find.sent, cmp.Or(account.Archive, roleFolder(account, mailbox.RoleArchive))}
	for i, folder := range folders {
		if folder == "" || slices.Contains(folders[:i], folder) {
			continue
		}
		if ctx.Err() != nil {
			return nil, ctx.Err() // the user opened another mail
		}
		var msgs []*classify.Msg
		if err := a.related(ctx, account.ID, folder, ids, &msgs); errors.Is(err, context.DeadlineExceeded) {
			continue // the other folders can still answer
		} else if err != nil {
			return nil, err
		}
		find.add(folder, msgs)
	}
	if len(find.out) < 2 {
		return []*Item{}, nil
	}
	slices.SortStableFunc(find.out, func(first, second *Item) int { return cmp.Compare(first.Date, second.Date) })
	return find.out, nil
}

// threadIDs are the ids of the conversation. There are none if the mail looks bad, or comes from a machine that names none.
func threadIDs(item *Item, body *mailbox.Body) []string {
	if item.Group == Spam || item.Group == Suspicious || item.Warn != "" {
		return nil
	}
	ids := mailID.FindAllString(body.References+" "+body.InReplyTo, -1)
	isMachine := item.Group == Patterned || item.Group == Leftover || item.Group == Single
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
	app     *App
	account store.Account
	index   *index
	sent    string
	have    map[string]bool // Gmail shows one mail in more than one folder
	out     []*Item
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
		i := slices.IndexFunc(t.index.items, func(item *Item) bool {
			return item.Account == t.account.ID && item.Group != Spam && folderOf(item) == folder && item.msg.UID == msg.UID && item.msg.UIDValidity == msg.UIDValidity
		})
		if i >= 0 {
			t.out = append(t.out, t.index.items[i])
		} else {
			t.out = append(t.out, t.app.liveItem(t.index, t.account, role, msg))
		}
	}
}
