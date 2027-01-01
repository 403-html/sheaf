package mailbox

import (
	"bytes"
	"cmp"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/smtp"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-message/mail"
)

// Mail is one mail to send. Bcc addresses never go in the header.
type Mail struct {
	From        *mail.Address
	To, Cc, Bcc []*mail.Address
	Subject     string
	Text        string
	InReplyTo   string
	References  string
	Files       []File
	Plain       bool   // the text is not Markdown
	ID          string // the Message-ID, set by Build
}

// texts writes the text, and also HTML if the text has formatting.
func (m *Mail) texts(text string, one func(mail.InlineHeader) (io.WriteCloser, error), many func() (*mail.InlineWriter, error)) error {
	put := func(make func(mail.InlineHeader) (io.WriteCloser, error), typ, s string) error {
		var h mail.InlineHeader
		h.SetContentType(typ, map[string]string{"charset": "utf-8"})
		w, err := make(h)
		if err != nil {
			return err
		}
		if _, err := w.Write([]byte(s)); err != nil {
			return err
		}
		return w.Close()
	}
	h, used := Rich(m.Text)
	if !used || m.Plain {
		return put(one, "text/plain", text)
	}
	w, err := many()
	if err != nil {
		return err
	}
	if err := put(w.CreatePart, "text/plain", text); err != nil {
		return err
	}
	if err := put(w.CreatePart, "text/html", strings.ReplaceAll(styled(h), "\n", "\r\n")); err != nil {
		return err
	}
	return w.Close()
}

// Build returns the raw mail. The library encodes the header values.
// Only a draft may have no address, and only a draft shows the Bcc addresses.
func (m *Mail) Build(draft bool) ([]byte, error) {
	var h mail.Header
	h.SetDate(time.Now())
	h.SetAddressList("From", []*mail.Address{m.From})
	if len(m.To) > 0 {
		h.SetAddressList("To", m.To)
	}
	if draft && len(m.Bcc) > 0 {
		h.SetAddressList("Bcc", m.Bcc)
	}
	if len(m.Cc) > 0 {
		h.SetAddressList("Cc", m.Cc)
	}
	h.SetSubject(clean(m.Subject))
	if err := h.GenerateMessageIDWithHostname(m.From.Address[strings.LastIndex(m.From.Address, "@")+1:]); err != nil {
		return nil, err
	}
	m.ID, _ = h.MessageID()
	if m.InReplyTo != "" {
		h.SetMsgIDList("In-Reply-To", []string{m.InReplyTo})
		refs := strings.Fields(strings.NewReplacer("<", " ", ">", " ").Replace(m.References))
		if len(refs) > 20 {
			refs = refs[len(refs)-20:]
		}
		if !slices.Contains(refs, m.InReplyTo) {
			refs = append(refs, m.InReplyTo)
		}
		h.SetMsgIDList("References", refs)
	}
	var b bytes.Buffer
	text := strings.ReplaceAll(strings.ReplaceAll(m.Text, "\r\n", "\n"), "\n", "\r\n")
	if len(m.Files) > 0 {
		err := m.withFiles(&b, h, text)
		return b.Bytes(), err
	}
	err := m.texts(text, func(t mail.InlineHeader) (io.WriteCloser, error) {
		h.Set("Content-Type", t.Get("Content-Type"))
		return mail.CreateSingleInlineWriter(&b, h)
	}, func() (*mail.InlineWriter, error) { return mail.CreateInlineWriter(&b, h) })
	return b.Bytes(), err
}

func (m *Mail) withFiles(b *bytes.Buffer, h mail.Header, text string) error {
	w, err := mail.CreateWriter(b, h)
	if err != nil {
		return err
	}
	err = m.texts(text, w.CreateSingleInline, w.CreateInline)
	for _, f := range m.Files {
		if err != nil {
			return err
		}
		typ, _, _ := mime.ParseMediaType(mime.TypeByExtension(strings.ToLower(filepath.Ext(f.Name))))
		// A mail as a file may not have base64, so it goes as plain data.
		if typ == "" || strings.HasPrefix(typ, "message/") || strings.HasPrefix(typ, "multipart/") {
			typ = "application/octet-stream"
		}
		var a mail.AttachmentHeader
		a.SetContentType(typ, nil)
		a.SetFilename(cmp.Or(clean(f.Name), "file"))
		a.Set("Content-Transfer-Encoding", "base64")
		p, err := w.CreateAttachment(a)
		if err != nil {
			return err
		}
		if _, err = p.Write(f.Data); err != nil {
			return err
		}
		if err = p.Close(); err != nil {
			return err
		}
	}
	if err != nil {
		return err
	}
	return w.Close()
}

// dialSMTP connects and logs in. Close the client after use.
func dialSMTP(cfg Config, size int) (*smtp.Client, error) {
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	d := &net.Dialer{Timeout: 20 * time.Second}
	var conn net.Conn
	var err error
	if cfg.Security == "tls" {
		conn, err = tls.DialWithDialer(d, "tcp", addr, nil)
	} else {
		conn, err = d.Dial("tcp", addr)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot connect to %s: %w", addr, err)
	}
	conn.SetDeadline(time.Now().Add(2*time.Minute + time.Duration(size/50_000)*time.Second)) // a slow line needs time for files
	c, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		conn.Close()
		return nil, err
	}
	switch cfg.Security {
	case "tls", "insecure":
	case "starttls":
		if err := c.StartTLS(&tls.Config{ServerName: cfg.Host}); err != nil {
			c.Close()
			return nil, err
		}
	default:
		c.Close()
		return nil, fmt.Errorf("unknown connection security %q", cfg.Security)
	}
	if ok, methods := c.Extension("AUTH"); ok {
		var auth smtp.Auth = smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)
		if list := strings.Fields(strings.ToUpper(methods)); !slices.Contains(list, "PLAIN") && slices.Contains(list, "LOGIN") {
			auth = &loginAuth{cfg.Username, cfg.Password}
		}
		if err := c.Auth(auth); err != nil {
			c.Close()
			return nil, fmt.Errorf("SMTP login failed: %w", err)
		}
	}
	return c, nil
}

// CheckSMTP tests the login. It sends nothing.
func CheckSMTP(cfg Config) error {
	c, err := dialSMTP(cfg, 0)
	if err != nil {
		return err
	}
	return c.Quit()
}

// Send gives the mail to the SMTP server. An error means that it was not sent.
func Send(cfg Config, m *Mail, raw []byte) error {
	c, err := dialSMTP(cfg, len(raw))
	if err != nil {
		return err
	}
	defer c.Close()
	if ok, v := c.Extension("SIZE"); ok {
		if n, _ := strconv.Atoi(v); n > 0 && len(raw) > n {
			return errors.New("the mail is too big for this server")
		}
	}
	if err := c.Mail(m.From.Address); err != nil {
		return err
	}
	for _, to := range slices.Concat(m.To, m.Cc, m.Bcc) {
		if err := c.Rcpt(to.Address); err != nil {
			return fmt.Errorf("%s: %w", to.Address, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(raw); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	c.Quit() // the server already accepted the mail
	return nil
}

// loginAuth is for servers without PLAIN. The connection already uses TLS.
type loginAuth struct{ user, password string }

func (a *loginAuth) Start(s *smtp.ServerInfo) (string, []byte, error) {
	if !s.TLS {
		return "", nil, errors.New("no login without TLS")
	}
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(from []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	if strings.Contains(strings.ToLower(string(from)), "user") {
		return []byte(a.user), nil
	}
	return []byte(a.password), nil
}

// Ping finds a lost connection before a step that must run only once.
func (s *Session) Ping() error { s.step(); return s.c.Noop().Wait() }

// Drop moves one mail to the trash.
func (s *Session) Drop(folder string, validity, uid uint32) error {
	trash, err := s.TrashFolder()
	if err != nil {
		return err
	}
	if err := s.openFolder(folder, validity); err != nil {
		return err
	}
	_, _, err = s.Transfer([]uint32{uid}, trash)
	return err
}

// Save stores a mail in a folder. A draft also gets the draft flag. The UID is 0 if the server does not tell it.
func (s *Session) Save(folder string, raw []byte, draft bool) (validity, uid uint32, err error) {
	s.step()
	flags := []imap.Flag{imap.FlagSeen}
	if draft {
		flags = append(flags, imap.FlagDraft)
	}
	c := s.c.Append(folder, int64(len(raw)), &imap.AppendOptions{Flags: flags, Time: time.Now()})
	for part := range slices.Chunk(raw, 256<<10) {
		s.step()
		if _, err := c.Write(part); err != nil {
			return 0, 0, err
		}
	}
	if err := c.Close(); err != nil {
		return 0, 0, err
	}
	d, err := c.Wait()
	if err != nil || d == nil {
		return 0, 0, err
	}
	return d.UIDValidity, uint32(d.UID), nil
}

// Locate finds a saved mail by its Message-ID, for servers that do not tell the UID.
func (s *Session) Locate(folder, id string) (validity, uid uint32, err error) {
	s.step()
	d, err := s.c.Select(folder, nil).Wait()
	if err != nil {
		return 0, 0, err
	}
	uid, err = s.find(id)
	return d.UIDValidity, uid, err
}
