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
	out := []*Item{}
	item, body, err := a.Read(id)
	if err != nil {
		return nil, err
	}
	ids := mailID.FindAllString(body.References+" "+body.InReplyTo, -1)
	// Mail from machines has a conversation only if it says so.
	machine := item.Group == Patterned || item.Group == Leftover || item.Group == Single
	if item.Group == Spam || item.Group == Suspicious || item.Warn != "" || machine && len(ids) == 0 {
		return out, nil
	}
	if own := mailID.FindString(body.MessageID); own != "" {
		ids = append(ids, own)
	}
	if len(ids) == 0 {
		return out, nil
	}
	if len(ids) > maxThread {
		ids = append(ids[:1:1], ids[len(ids)-maxThread+1:]...)
	}
	account, err := a.account(item.Account)
	if err != nil {
		return nil, err
	}
	index, err := a.indexed()
	if err != nil {
		return nil, err
	}
	sent := roleFolder(account, mailbox.RoleSent)
	have := map[string]bool{}
	folders := []string{folderOf(item), mailbox.Inbox, sent, cmp.Or(account.Archive, roleFolder(account, mailbox.RoleArchive))}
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
		for _, msg := range msgs {
			// Gmail shows one mail in more than one folder.
			if msg.MessageID != "" && have[msg.MessageID] {
				continue
			}
			have[msg.MessageID] = true
			place := slices.IndexFunc(index.items, func(first *Item) bool {
				return first.Account == account.ID && first.Group != Spam && folderOf(first) == folder && first.msg.UID == msg.UID && first.msg.UIDValidity == msg.UIDValidity
			})
			if place >= 0 {
				out = append(out, index.items[place])
				continue
			}
			role := ""
			if folder == sent {
				role = mailbox.RoleSent
			}
			out = append(out, a.liveItem(index, account, role, msg))
		}
	}
	if len(out) < 2 {
		return []*Item{}, nil
	}
	slices.SortStableFunc(out, func(first, second *Item) int { return cmp.Compare(first.Date, second.Date) })
	return out, nil
}
