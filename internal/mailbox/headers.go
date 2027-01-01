package mailbox

import (
	"bytes"
	"cmp"
	"mime"
	"net/mail"
	"regexp"
	"slices"
	"strings"

	"github.com/emersion/go-imap/v2"
	"golang.org/x/net/html/charset"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/pattern"
)

var decoder = &mime.WordDecoder{CharsetReader: charset.NewReaderLabel}

var section = &imap.FetchItemBodySection{Specifier: imap.PartSpecifierHeader, Peek: true, HeaderFields: []string{
	"From", "To", "Subject", "Message-ID", "Auto-Submitted", "Precedence", "List-Unsubscribe", "List-Unsubscribe-Post", "List-Post", "Authentication-Results",
	"X-Spam-Flag", "X-Spam-Status", "X-Spam", "X-Spam-Level", "X-Rspamd-Action", "X-Spamd-Bar", "X-Forefront-Antispam-Report",
	"X-GMX-Antispam", "X-Barracuda-Spam-Status", "X-Barracuda-Spam-Flag", "X-OVH-SPAMSTATE", "X-DSPAM-Result", "X-Bogosity", "X-Yandex-Spam"}}

// Headers reads the header lines of the given mails.
func (s *Session) Headers(box *Box, uids []uint32) ([]*classify.Msg, error) {
	s.step()
	bufs, err := s.c.Fetch(uidSet(uids), &imap.FetchOptions{UID: true, Flags: true, InternalDate: true, BodySection: []*imap.FetchItemBodySection{section}}).Collect()
	if err != nil {
		return nil, err
	}
	var out []*classify.Msg
	for _, fetched := range bufs {
		if len(fetched.BodySection) == 0 {
			continue
		}
		msg, ham := ParseHeader(fetched.BodySection[0].Bytes), false
		uid := uint32(fetched.UID)
		msg.UIDValidity, msg.UID, msg.Date, msg.Flagged, msg.Seen = box.Validity, uid, fetched.InternalDate.Unix(), slices.Contains(fetched.Flags, imap.FlagFlagged), slices.Contains(fetched.Flags, imap.FlagSeen)
		for _, flag := range fetched.Flags {
			switch strings.ToLower(string(flag)) {
			case "$junk", "junk":
				msg.SpamFlag = true
			case "$notjunk", "notjunk", "nonjunk":
				ham = true
			}
		}
		msg.SpamFlag = msg.SpamFlag && !ham // you, or another mail app, said that it is good
		out = append(out, msg)
	}
	return out, nil
}

// spamMark knows the headers of common spam filters.
func spamMark(header mail.Header) bool {
	low := func(key string) string { return strings.ToLower(strings.TrimSpace(header.Get(key))) }
	for _, key := range []string{"X-Spam-Flag", "X-Spam-Status", "X-Spam", "X-Barracuda-Spam-Status", "X-Barracuda-Spam-Flag", "X-OVH-SPAMSTATE", "X-DSPAM-Result", "X-Bogosity"} {
		if spamYes.MatchString(low(key)) {
			return true
		}
	}
	switch low("X-Rspamd-Action") {
	case "reject", "add header", "rewrite subject", "quarantine":
		return true
	}
	mark := low("X-GMX-Antispam")
	return strings.HasPrefix(low("X-Spam-Level"), "*****") || strings.HasPrefix(low("X-Spamd-Bar"), "+++++") ||
		highSCL.MatchString(low("X-Forefront-Antispam-Report")) || low("X-Yandex-Spam") == "4" || mark != "" && mark[0] >= '1' && mark[0] <= '9'
}

var spamYes = regexp.MustCompile(`^(yes|true|v?spam)\b`)

var highSCL = regexp.MustCompile(`(^|;)\s*scl:[5-9]`) // Microsoft spam level

var bareFrom = regexp.MustCompile(`^([^<>]*)<([^<>@\s]+@[^<>@\s]+)>\s*$`)

// ParseHeader reads the facts from raw header lines.
func ParseHeader(raw []byte) *classify.Msg {
	msg := &classify.Msg{}
	message, err := mail.ReadMessage(bytes.NewReader(append(bytes.TrimRight(raw, "\r\n"), "\r\n\r\n"...)))
	if err != nil {
		msg.ManyFrom = true
		return msg
	}
	header := message.Header
	msg.Subject = decode(header.Get("Subject"))
	msg.MessageID = strings.Trim(strings.TrimSpace(header.Get("Message-ID")), "<>")
	msg.ListUnsub, msg.ListPost = header.Get("List-Unsubscribe") != "", header.Get("List-Post") != "" && !strings.EqualFold(header.Get("List-Post"), "NO")
	msg.Auto = strings.ToLower(header.Get("Auto-Submitted"))
	if msg.Auto == "" || msg.Auto == "no" {
		msg.Auto = strings.ToLower(header.Get("Precedence"))
	}
	msg.Unsub = clean(header.Get("List-Unsubscribe"))
	msg.UnsubPost = strings.EqualFold(strings.TrimSpace(header.Get("List-Unsubscribe-Post")), "List-Unsubscribe=One-Click")
	if to, err := (&mail.AddressParser{WordDecoder: decoder}).ParseList(header.Get("To")); err == nil {
		var names []string
		for _, address := range to {
			names = append(names, clean(cmp.Or(address.Name, address.Address)))
		}
		msg.To = strings.Join(names, ", ")
	}
	// Only the first header comes from the receiving server.
	msg.DMARCFail = strings.Contains(strings.ToLower(header.Get("Authentication-Results")), "dmarc=fail")
	msg.AuthPass = strings.Contains(strings.ToLower(header.Get("Authentication-Results")), "dmarc=pass")

	msg.SpamFlag = spamMark(header) || pattern.SpamTag(msg.Subject)

	from := header["From"]
	if len(from) != 1 {
		msg.ManyFrom = true
	}
	if len(from) > 0 {
		list, err := (&mail.AddressParser{WordDecoder: decoder}).ParseList(from[0])
		if err == nil && len(list) > 0 {
			msg.FromName, msg.FromAddr = decode(list[0].Name), strings.ToLower(clean(list[0].Address))
			msg.ManyFrom = msg.ManyFrom || len(list) > 1
		} else if match := bareFrom.FindStringSubmatch(from[0]); match != nil {
			// Many senders forget the quotes, as in: Foo, Inc. <a@b.c>
			msg.FromName, msg.FromAddr = strings.Trim(decode(match[1]), `" `), strings.ToLower(match[2])
		} else {
			msg.FromName, msg.ManyFrom = decode(from[0]), true
		}
	}
	return msg
}

func decode(text string) string {
	if decoded, err := decoder.DecodeHeader(text); err == nil {
		text = decoded
	}
	return clean(text)
}

func clean(text string) string {
	return strings.Join(strings.Fields(strings.ToValidUTF8(text, "\uFFFD")), " ")
}
