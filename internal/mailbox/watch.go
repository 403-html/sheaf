package mailbox

import (
	"errors"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// ErrNoWatch means that the server can not report new mail.
var ErrNoWatch = errors.New("this server does not report new mail")

// Watch waits on the inbox and calls Config.OnMail for new mail.
// It returns nil after stop, or an error if the connection ends.
func (s *Session) Watch(stop <-chan struct{}) error {
	s.step()
	if !s.c.Caps().Has(imap.CapIdle) {
		return ErrNoWatch
	}
	if _, err := s.c.Select("INBOX", &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
		return err
	}
	idle, err := s.c.Idle()
	if err != nil {
		return err
	}
	s.timer.Stop() // a quiet inbox is not a dead server
	s.watching.Store(true)
	defer s.watching.Store(false)
	select {
	case <-stop:
		s.step()
		return errors.Join(idle.Close(), idle.Wait())
	case <-s.c.Closed():
		return ErrDropped
	}
}

func (s *Session) options(onMail func()) *imapclient.Options {
	if onMail == nil {
		return nil
	}
	return &imapclient.Options{UnilateralDataHandler: &imapclient.UnilateralDataHandler{
		Mailbox: func(change *imapclient.UnilateralDataMailbox) {
			if change.NumMessages != nil && s.watching.Load() {
				onMail()
			}
		},
	}}
}
