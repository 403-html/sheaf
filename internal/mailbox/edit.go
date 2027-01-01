package mailbox

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/emersion/go-imap/v2"
)

var (
	ErrFolderName   = errors.New("This folder name is not allowed")
	ErrFolderTaken  = errors.New("There is already a folder with this name")
	ErrFolderFull   = errors.New("There is still mail in this folder, so it stays")
	ErrFolderParent = errors.New("Remove the folders inside it first")
)

// leafOK keeps signs away that have a meaning for the server.
func leafOK(name, delim string) bool {
	return name != "" && len(name) <= 100 && name == strings.TrimSpace(name) && !strings.EqualFold(name, Inbox) &&
		!strings.ContainsAny(name, `%*"\/`) && !strings.Contains(name, delim) && strings.IndexFunc(name, unicode.IsControl) < 0
}

// Delim returns the sign between a folder and the folder inside it.
func (s *Session) Delim() (string, error) {
	boxes, err := s.list()
	for _, listed := range boxes {
		if listed.Delim != 0 {
			return string(listed.Delim), err
		}
	}
	return "/", err
}

func (s *Session) free(name string) error {
	boxes, err := s.list()
	for _, listed := range boxes {
		if strings.EqualFold(listed.Mailbox, name) {
			return ErrFolderTaken
		}
	}
	return err
}

// ErrFolderOwn tells that the provider keeps this folder for itself.
var ErrFolderOwn = errors.New("the mail server does not let this folder go")

func refused(err error) error { return fmt.Errorf("the mail server refused this: %w", err) }

// CreateFolder makes a folder, inside another one if parent is set. It returns the full name.
func (s *Session) CreateFolder(parent, leaf string) (string, error) {
	delim, err := s.Delim()
	if err != nil {
		return "", err
	}
	if !leafOK(leaf, delim) {
		return "", ErrFolderName
	}
	name := leaf
	if parent != "" {
		name = parent + delim + leaf
	}
	if err := s.free(name); err != nil {
		return "", err
	}
	if err = s.c.Create(name, nil).Wait(); err != nil && parent == "" {
		// Some servers allow new folders only below INBOX.
		if below := Inbox + delim + leaf; s.free(below) == nil && s.c.Create(below, nil).Wait() == nil {
			name, err = below, nil
		}
	}
	if err != nil {
		return "", refused(err)
	}
	_ = s.c.Subscribe(name).Wait() // only for other mail apps, which show subscribed folders
	return name, nil
}

// Recreate makes a folder again if it is gone.
func (s *Session) Recreate(name string) error {
	if s.Exists(name) == nil {
		return nil
	}
	if err := s.c.Create(name, nil).Wait(); err != nil {
		return refused(err)
	}
	_ = s.c.Subscribe(name).Wait() // only for other mail apps
	return nil
}

// leave opens the inbox, because some servers do not change an open folder.
func (s *Session) leave() error {
	s.step()
	_, err := s.c.Select(Inbox, &imap.SelectOptions{ReadOnly: true}).Wait()
	return err
}

// Inside reports whether a folder has folders in it.
func (s *Session) Inside(name string) (bool, error) {
	delim, err := s.Delim()
	if err != nil {
		return false, err
	}
	boxes, err := s.list()
	for _, listed := range boxes {
		if strings.HasPrefix(listed.Mailbox, name+delim) {
			return true, err
		}
	}
	return false, err
}

// RemoveFolder deletes an empty folder. The server would delete its mail too, so it counts first.
func (s *Session) RemoveFolder(name string) error {
	inside, err := s.Inside(name)
	if err != nil {
		return err
	}
	if inside {
		return ErrFolderParent
	}
	s.step()
	// Not STATUS: WP forgets the quotes around a name with a space, and that breaks the connection.
	selected, err := s.c.Select(name, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return refused(err)
	}
	if selected.NumMessages > 0 {
		return ErrFolderFull
	}
	if err := s.leave(); err != nil {
		return err
	}
	if err := s.c.Delete(name).Wait(); err != nil {
		if refusal := (*imap.Error)(nil); errors.As(err, &refusal) && refusal.Type == imap.StatusResponseTypeNo {
			return fmt.Errorf("%w: %s", ErrFolderOwn, refusal.Text)
		}
		return refused(err)
	}
	_ = s.c.Unsubscribe(name).Wait() // only for other mail apps
	return nil
}
