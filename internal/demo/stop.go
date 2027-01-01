package demo

import (
	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
)

// Check looks at a command before the server runs it. An error refuses the command. It can also wait.
type Check func(command, folder string) error

// Stop sets the check, for a server that says no to something. Nil takes it away.
func (s *Server) Stop(check Check) { s.check.Store(&check) }

// No is the answer of a server that refuses a command.
func No(text string) error { return &imap.Error{Type: imap.StatusResponseTypeNo, Text: text} }

// session asks the check first.
type session struct {
	imapserver.SessionIMAP4rev2
	server *Server
}

func (s session) ask(command, folder string) error {
	if check := s.server.check.Load(); check != nil && *check != nil {
		return (*check)(command, folder)
	}
	return nil
}

func (s session) Select(folder string, opt *imap.SelectOptions) (*imap.SelectData, error) {
	if err := s.ask("SELECT", folder); err != nil {
		return nil, err
	}
	return s.SessionIMAP4rev2.Select(folder, opt)
}

func (s session) Create(folder string, opt *imap.CreateOptions) error {
	if err := s.ask("CREATE", folder); err != nil {
		return err
	}
	return s.SessionIMAP4rev2.Create(folder, opt)
}

// Append tells the number of the new mail only if the server says that it can.
func (s session) Append(folder string, text imap.LiteralReader, opt *imap.AppendOptions) (*imap.AppendData, error) {
	data, err := s.SessionIMAP4rev2.Append(folder, text, opt)
	if !s.server.tellsUID {
		return nil, err
	}
	return data, err
}

func (s session) Delete(folder string) error {
	if err := s.ask("DELETE", folder); err != nil {
		return err
	}
	return s.SessionIMAP4rev2.Delete(folder)
}

func (s session) Move(answer *imapserver.MoveWriter, mails imap.NumSet, folder string) error {
	if err := s.ask("MOVE", folder); err != nil {
		return err
	}
	return s.SessionIMAP4rev2.Move(answer, mails, folder)
}
