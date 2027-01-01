package mailbox

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-message"
	_ "github.com/emersion/go-message/charset"

	"github.com/403-html/sheaf/internal/markup"
)

const maxMail = 30 << 20

// ErrGone means that the mail left the folder after the last scan.
var ErrGone = errors.New("This mail is no longer here")

type File struct {
	Name string `json:"name"`
	Size int    `json:"size"`
	Data []byte `json:"-"`
}

type Body struct {
	Text  string
	HTML  string
	Files []File

	MessageID, References string
	InReplyTo             string
	ReplyTo, To, Cc, Bcc  []string // as "Name <addr>"
	Cut                   bool     // the mail is too big, so the end is missing
	Unsub                 string   // a link from the text
	Size                  int64    // of the full mail
	Origin                Origin
}

func (s *Session) openFolder(folder string, validity uint32) error {
	s.step()
	selected, err := s.c.Select(folder, nil).Wait()
	if err == nil && selected.UIDValidity != validity {
		err = ErrGone
	}
	return err
}

// Read gets one full mail. It does not change the read state.
func (s *Session) Read(folder string, validity, uid uint32) (*Body, error) {
	if err := s.openFolder(folder, validity); err != nil {
		return nil, err
	}
	bufs, err := s.c.Fetch(uidSet([]uint32{uid}), &imap.FetchOptions{UID: true, RFC822Size: true, BodySection: []*imap.FetchItemBodySection{
		{Peek: true, Partial: &imap.SectionPartial{Size: maxMail}}}}).Collect()
	if err != nil {
		return nil, err
	}
	if len(bufs) == 0 || len(bufs[0].BodySection) == 0 {
		return nil, ErrGone
	}
	body := ParseBody(bufs[0].BodySection[0].Bytes)
	body.Size = bufs[0].RFC822Size
	body.Cut = len(bufs[0].BodySection[0].Bytes) >= maxMail
	return body, nil
}

// SetFlag changes the star or the read state on the server.
func (s *Session) SetFlag(folder string, validity uint32, uids []uint32, seen, isOn bool) error {
	if err := s.openFolder(folder, validity); err != nil {
		return err
	}
	flags := imap.StoreFlags{Op: imap.StoreFlagsDel, Silent: true, Flags: []imap.Flag{imap.FlagFlagged}}
	if isOn {
		flags.Op = imap.StoreFlagsAdd
	}
	if seen {
		flags.Flags[0] = imap.FlagSeen
	}
	return s.c.Store(uidSet(uids), &flags, nil).Close()
}

// ParseBody reads what it can. Broken mails give a partial result.
func ParseBody(raw []byte) *Body {
	body := &Body{Files: []File{}}
	entity, err := message.Read(bytes.NewReader(raw))
	if entity == nil {
		body.Text = valid(raw)
		return body
	}
	_ = err // an unknown charset still gives a usable entity
	images := map[string]string{}
	replyInfo(body, entity)
	body.Origin = originOf(entity.Header)
	_ = entity.Walk(func(_ []int, part *message.Entity, err error) error { // a broken part ends the walk, and the others stay
		if part == nil {
			return err
		}
		body.add(part, images)
		return nil
	})
	for id, uri := range images {
		body.HTML = strings.ReplaceAll(body.HTML, "cid:"+id, uri)
	}
	if body.Text == "" && body.HTML != "" {
		body.Text = markup.Plain(body.HTML)
	}
	body.Unsub = markup.FindUnsub(body.HTML, body.Text)
	return body
}

func valid(data []byte) string { return strings.ToValidUTF8(string(data), "\uFFFD") }

// add puts one part of a mail in its place: the text, a picture of the text, or a file.
func (b *Body) add(part *message.Entity, images map[string]string) {
	typ, params, _ := part.Header.ContentType()
	if strings.HasPrefix(typ, "multipart/") {
		return
	}
	disposition, more, _ := part.Header.ContentDisposition()
	data, _ := io.ReadAll(part.Body)
	name := cmp.Or(more["filename"], params["name"])
	isFile := disposition == "attachment"
	id := strings.Trim(part.Header.Get("Content-Id"), "<> ")
	switch {
	case !isFile && name == "" && (typ == "text/plain" || typ == ""):
		b.Text += valid(data)
	case !isFile && name == "" && typ == "text/html":
		b.HTML += valid(data)
	case !isFile && id != "" && imageType[typ]:
		images[id] = "data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(data)
	default:
		b.Files = append(b.Files, File{cmp.Or(clean(decode(name)), "file"), len(data), data})
	}
}

var imageType = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

func replyInfo(body *Body, entity *message.Entity) {
	body.MessageID = strings.Trim(strings.TrimSpace(entity.Header.Get("Message-Id")), "<>")
	body.References = entity.Header.Get("References")
	body.InReplyTo = strings.Trim(strings.TrimSpace(entity.Header.Get("In-Reply-To")), "<>")
	list := func(key string) []string {
		out := []string{}
		addresses, err := (&mail.AddressParser{WordDecoder: decoder}).ParseList(entity.Header.Get(key))
		if err != nil {
			return out
		}
		for _, address := range addresses {
			if address.Name == "" {
				out = append(out, address.Address)
			} else {
				out = append(out, fmt.Sprintf("%s <%s>", strings.NewReplacer(",", " ", "<", " ", ">", " ", `"`, " ").Replace(clean(address.Name)), address.Address))
			}
		}
		return out
	}
	body.To, body.Cc, body.Bcc = list("To"), list("Cc"), list("Bcc")
	if body.ReplyTo = list("Reply-To"); len(body.ReplyTo) == 0 {
		body.ReplyTo = list("From")
	}
}
