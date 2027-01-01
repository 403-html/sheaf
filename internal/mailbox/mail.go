package mailbox

import (
	"bytes"
	"cmp"
	"io"
	"mime"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-message/mail"

	"github.com/403-html/sheaf/internal/markup"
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
	htmlText, used := markup.Rich(m.Text)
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
	if err := put(alternatives.CreatePart, "text/html", strings.ReplaceAll(markup.Styled(htmlText), "\n", "\r\n")); err != nil {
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
