package core

import (
	"net/mail"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/mailbox"
)

const (
	keptBodies = 8 // opened mails that stay in memory
)

// Read loads one mail. Bodies stay in memory only.
func (c *Core) Read(id int64) (*Item, *mailbox.Body, error) {
	index, err := c.Indexed()
	if err != nil {
		return nil, nil, err
	}
	item := c.item(index, id)
	if item == nil {
		return nil, nil, mailbox.ErrGone
	}
	reader := &c.Reader
	if body := reader.cached(id); body != nil {
		return item, body, nil
	}
	reader.Mu.Lock()
	defer reader.Mu.Unlock()
	if body := reader.cached(id); body != nil {
		return item, body, nil
	}
	var loaded *mailbox.Body
	if err := c.Use(item.Account, func(session *mailbox.Session) (err error) {
		loaded, err = session.Read(FolderOf(item), item.Msg.UIDValidity, item.Msg.UID)
		return
	}); err != nil {
		return nil, nil, err
	}
	reader.cache.Lock()
	defer reader.cache.Unlock()
	if len(reader.order) >= keptBodies {
		delete(reader.bodies, reader.order[0])
		reader.order = reader.order[1:]
	}
	if reader.bodies == nil {
		reader.bodies = map[int64]*mailbox.Body{}
	}
	reader.bodies[id] = loaded
	reader.order = append(reader.order, id)
	return item, loaded, nil
}

// AnswersAway returns the addresses for answers that are not in the domain of the sender.
func AnswersAway(item *Item, body *mailbox.Body) []string {
	away := []string{}
	for _, address := range body.ReplyTo {
		if sender, err := mail.ParseAddress(address); err == nil && classify.Domain(sender.Address) != classify.Domain(item.Addr) {
			away = append(away, sender.Address)
		}
	}
	return away
}
