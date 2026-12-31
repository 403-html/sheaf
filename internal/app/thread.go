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

// A strange sender can write any id. A short one would match other mail.
var mailID = regexp.MustCompile(`[^\s<>"\\\\]{4,200}@[^\s<>"\\\\]{2,200}`)

const threadTime = 25 * time.Second // for one folder

// related stops when the user opens another mail, or when the server is too slow.
func (a *App) related(ctx context.Context, acct int64, folder string, ids []string, msgs *[]*classify.Msg) error {
	return a.threadUse(ctx, acct, func(s *mailbox.Session) (err error) {
		*msgs, err = s.Related(folder, ids)
		return
	})
}

// threadUse runs a search that can be slow. It stops at the time limit, or when the user leaves.
func (a *App) threadUse(ctx context.Context, acct int64, f func(*mailbox.Session) error) error {
	a.threads.mu.Lock()
	defer a.threads.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	slow, cancel := context.WithTimeout(ctx, threadTime)
	defer cancel()
	err := a.useOf(&a.threads, acct, func(s *mailbox.Session) (err error) {
		if slow.Err() != nil {
			return mailbox.ErrGone // no new try
		}
		defer context.AfterFunc(slow, s.Cut)()
		return f(s)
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
	it, b, err := a.Read(id)
	if err != nil {
		return nil, err
	}
	ids := mailID.FindAllString(b.References+" "+b.InReplyTo, -1)
	// Mail from machines has a conversation only if it says so.
	machine := it.Group == Patterned || it.Group == Leftover || it.Group == Single
	if it.Group == Spam || it.Group == Suspicious || it.Warn != "" || machine && len(ids) == 0 {
		return out, nil
	}
	if own := mailID.FindString(b.MessageID); own != "" {
		ids = append(ids, own)
	}
	if len(ids) == 0 {
		return out, nil
	}
	if len(ids) > 12 {
		ids = append(ids[:1:1], ids[len(ids)-11:]...)
	}
	ac, err := a.account(it.Account)
	if err != nil {
		return nil, err
	}
	ix, err := a.indexed()
	if err != nil {
		return nil, err
	}
	sent := roleFolder(ac, "sent")
	have := map[string]bool{}
	folders := []string{folderOf(it), mailbox.Inbox, sent, cmp.Or(ac.Archive, roleFolder(ac, "archive"))}
	for i, f := range folders {
		if f == "" || slices.Contains(folders[:i], f) {
			continue
		}
		if ctx.Err() != nil {
			return nil, ctx.Err() // the user opened another mail
		}
		var msgs []*classify.Msg
		if err := a.related(ctx, ac.ID, f, ids, &msgs); errors.Is(err, context.DeadlineExceeded) {
			continue // the other folders can still answer
		} else if err != nil {
			return nil, err
		}
		for _, m := range msgs {
			// Gmail shows one mail in more than one folder.
			if m.MessageID != "" && have[m.MessageID] {
				continue
			}
			have[m.MessageID] = true
			j := slices.IndexFunc(ix.items, func(x *Item) bool {
				return x.Account == ac.ID && x.Group != Spam && folderOf(x) == f && x.msg.UID == m.UID && x.msg.UIDValidity == m.UIDValidity
			})
			if j >= 0 {
				out = append(out, ix.items[j])
				continue
			}
			role := ""
			if f == sent {
				role = "sent"
			}
			out = append(out, a.liveItem(ix, ac, role, m))
		}
	}
	if len(out) < 2 {
		return []*Item{}, nil
	}
	slices.SortStableFunc(out, func(x, y *Item) int { return cmp.Compare(x.Date, y.Date) })
	return out, nil
}
