package shelves

import (
	"slices"

	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/mailbox"
)

// wholeFolder reads all mails of a folder, and their ids.
func wholeFolder(session *mailbox.Session, acct int64, name string) (todo core.Job, ids []string, err error) {
	box, err := session.Folder(name, true)
	if err != nil {
		return todo, nil, err
	}
	todo = core.Job{Title: name, All: true}
	for chunk := range slices.Chunk(box.UIDs, core.HeaderStep) {
		msgs, err := session.Headers(box, chunk)
		if err != nil {
			return todo, nil, err
		}
		for _, msg := range msgs {
			msg.Account, msg.Folder = acct, name
			if msg.MessageID != "" {
				ids = append(ids, msg.MessageID)
			}
		}
		todo.Msgs = append(todo.Msgs, msgs...)
	}
	return todo, ids, nil
}
