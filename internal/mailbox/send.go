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

const (
	maxRefs  = 20 // mails of a thread in the header
	dialTime = 20 * time.Second
	sendTime = 2 * time.Minute
	slowLine = 50_000 // bytes in a second
	sendStep = 256 << 10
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
	put := func(make func(mail.InlineHeader) (io.WriteCloser, error), typ, content string) error {
		var header mail.InlineHeader
		header.SetContentType(typ, map[string]string{"charset": "utf-8"})
		writer, err := make(header)
		if err != nil {
			return err
		}
		if _, err := writer.Write([]byte(content)); err != nil {
			return err
		}
		return writer.Close()
	}
	markup, used := Rich(m.Text)
	if !used || m.Plain {
		return put(one, "text/plain", text)
	}
	alternatives, err := many()
	if err != nil {
		return err
	}
	if err := put(alternatives.CreatePart, "text/plain", text); err != nil {
		return err
	}
	if err := put(alternatives.CreatePart, "text/html", strings.ReplaceAll(styled(markup), "\n", "\r\n")); err != nil {
		return err
	}
	return alternatives.Close()
}

// Build returns the raw mail. The library encodes the header values.
// Only a draft may have no address, and only a draft shows the Bcc addresses.
func (m *Mail) Build(draft bool) ([]byte, error) {
	var header mail.Header
	header.SetDate(time.Now())
	header.SetAddressList("From", []*mail.Address{m.From})
	if len(m.To) > 0 {
		header.SetAddressList("To", m.To)
	}
	if draft && len(m.Bcc) > 0 {
		header.SetAddressList("Bcc", m.Bcc)
	}
	if len(m.Cc) > 0 {
		header.SetAddressList("Cc", m.Cc)
	}
	header.SetSubject(clean(m.Subject))
	if err := header.GenerateMessageIDWithHostname(m.From.Address[strings.LastIndex(m.From.Address, "@")+1:]); err != nil {
		return nil, err
	}
	m.ID, _ = header.MessageID()
	if m.InReplyTo != "" {
		header.SetMsgIDList("In-Reply-To", []string{m.InReplyTo})
		refs := strings.Fields(strings.NewReplacer("<", " ", ">", " ").Replace(m.References))
		if len(refs) > maxRefs {
			refs = refs[len(refs)-maxRefs:]
		}
		if !slices.Contains(refs, m.InReplyTo) {
			refs = append(refs, m.InReplyTo)
		}
		header.SetMsgIDList("References", refs)
	}
	var buffer bytes.Buffer
	text := strings.ReplaceAll(strings.ReplaceAll(m.Text, "\r\n", "\n"), "\n", "\r\n")
	if len(m.Files) > 0 {
		err := m.withFiles(&buffer, header, text)
		return buffer.Bytes(), err
	}
	err := m.texts(text, func(mimeHeader mail.InlineHeader) (io.WriteCloser, error) {
		header.Set("Content-Type", mimeHeader.Get("Content-Type"))
		return mail.CreateSingleInlineWriter(&buffer, header)
	}, func() (*mail.InlineWriter, error) { return mail.CreateInlineWriter(&buffer, header) })
	return buffer.Bytes(), err
}

func (m *Mail) withFiles(buffer *bytes.Buffer, header mail.Header, text string) error {
	mailWriter, err := mail.CreateWriter(buffer, header)
	if err != nil {
		return err
	}
	err = m.texts(text, mailWriter.CreateSingleInline, mailWriter.CreateInline)
	for _, file := range m.Files {
		if err != nil {
			return err
		}
		typ, _, _ := mime.ParseMediaType(mime.TypeByExtension(strings.ToLower(filepath.Ext(file.Name))))
		// A mail as a file may not have base64, so it goes as plain data.
		if typ == "" || strings.HasPrefix(typ, "message/") || strings.HasPrefix(typ, "multipart/") {
			typ = "application/octet-stream"
		}
		var fileHeader mail.AttachmentHeader
		fileHeader.SetContentType(typ, nil)
		fileHeader.SetFilename(cmp.Or(clean(file.Name), "file"))
		fileHeader.Set("Content-Transfer-Encoding", "base64")
		writer, err := mailWriter.CreateAttachment(fileHeader)
		if err != nil {
			return err
		}
		if _, err = writer.Write(file.Data); err != nil {
			return err
		}
		if err = writer.Close(); err != nil {
			return err
		}
	}
	if err != nil {
		return err
	}
	return mailWriter.Close()
}

// dialSMTP connects and logs in. Close the client after use.
func dialSMTP(cfg Config, size int) (*smtp.Client, error) {
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	dialer := &net.Dialer{Timeout: dialTime}
	var conn net.Conn
	var err error
	if cfg.Security == TLS {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, nil)
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot connect to %s: %w", addr, err)
	}
	// A slow line needs time for files.
	if err := conn.SetDeadline(time.Now().Add(sendTime + time.Duration(size/slowLine)*time.Second)); err != nil {
		conn.Close()
		return nil, err
	}
	client, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		conn.Close()
		return nil, err
	}
	switch cfg.Security {
	case TLS, "insecure":
	case StartTLS:
		if err := client.StartTLS(&tls.Config{ServerName: cfg.Host}); err != nil {
			client.Close()
			return nil, err
		}
	default:
		client.Close()
		return nil, fmt.Errorf("unknown connection security %q", cfg.Security)
	}
	if ok, methods := client.Extension("AUTH"); ok {
		auth := smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)
		if list := strings.Fields(strings.ToUpper(methods)); !slices.Contains(list, "PLAIN") && slices.Contains(list, "LOGIN") {
			auth = &loginAuth{cfg.Username, cfg.Password}
		}
		if err := client.Auth(auth); err != nil {
			client.Close()
			return nil, fmt.Errorf("SMTP login failed: %w", err)
		}
	}
	return client, nil
}

// CheckSMTP tests the login. It sends nothing.
func CheckSMTP(cfg Config) error {
	client, err := dialSMTP(cfg, 0)
	if err != nil {
		return err
	}
	return client.Quit()
}

// Send gives the mail to the SMTP server. An error means that it was not sent.
func Send(cfg Config, mail *Mail, raw []byte) error {
	client, err := dialSMTP(cfg, len(raw))
	if err != nil {
		return err
	}
	defer client.Close()
	if ok, limit := client.Extension("SIZE"); ok {
		if limitBytes, _ := strconv.Atoi(limit); limitBytes > 0 && len(raw) > limitBytes {
			return errors.New("the mail is too big for this server")
		}
	}
	if err := client.Mail(mail.From.Address); err != nil {
		return err
	}
	for _, to := range slices.Concat(mail.To, mail.Cc, mail.Bcc) {
		if err := client.Rcpt(to.Address); err != nil {
			return fmt.Errorf("%s: %w", to.Address, err)
		}
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(raw); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	_ = client.Quit() // the server already accepted the mail
	return nil
}

// loginAuth is for servers without PLAIN. The connection already uses TLS.
type loginAuth struct{ user, password string }

func (a *loginAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	if !server.TLS {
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
	command := s.c.Append(folder, int64(len(raw)), &imap.AppendOptions{Flags: flags, Time: time.Now()})
	for part := range slices.Chunk(raw, sendStep) {
		s.step()
		if _, err := command.Write(part); err != nil {
			return 0, 0, err
		}
	}
	if err := command.Close(); err != nil {
		return 0, 0, err
	}
	saved, err := command.Wait()
	if err != nil || saved == nil {
		return 0, 0, err
	}
	return saved.UIDValidity, uint32(saved.UID), nil
}

// Locate finds a saved mail by its Message-ID, for servers that do not tell the UID.
func (s *Session) Locate(folder, id string) (validity, uid uint32, err error) {
	s.step()
	selected, err := s.c.Select(folder, nil).Wait()
	if err != nil {
		return 0, 0, err
	}
	uid, err = s.find(id)
	return selected.UIDValidity, uid, err
}
