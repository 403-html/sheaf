package mailbox

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-message"
	"golang.org/x/net/html"

	"github.com/403-html/sheaf/internal/classify"
)

var roleAttr = map[imap.MailboxAttr]string{imap.MailboxAttrSent: "sent", imap.MailboxAttrDrafts: "drafts", imap.MailboxAttrTrash: "trash",
	imap.MailboxAttrArchive: "archive", imap.MailboxAttrAll: "archive", imap.MailboxAttrJunk: "spam"}

var roleName = []struct {
	role string
	re   *regexp.Regexp
}{
	{"sent", regexp.MustCompile(`(?i)^(sent|sent (items|messages|mail)|gesendet.*|wysłane|elementy wysłane|envoyés|enviados|posta inviata|verzonden.*)$`)},
	{"drafts", regexp.MustCompile(`(?i)^(drafts?|entwürfe|szkice|kopie robocze|brouillons|borradores|bozze|concepten)$`)},
	{"archive", regexp.MustCompile(`(?i)^(archives?|archiv|archiwum|archivo|archivio|archief|archived)$`)},
	{"trash", regexp.MustCompile(`(?i)^(trash|bin|deleted( (items|messages))?|papierkorb|gelöscht.*|kosz|elementy usunięte|corbeille|papelera|cestino|prullenbak)$`)},
}

// Role is a folder and its purpose. The server mark wins over the name.
type Role struct{ Name, Role string }

func (s *Session) Roles() ([]Role, error) {
	boxes, err := s.list()
	if err != nil {
		return nil, err
	}
	out := []Role{}
	used := map[string]bool{}
	for _, b := range boxes {
		if slices.Contains(b.Attrs, imap.MailboxAttrNoSelect) || b.Mailbox == Inbox {
			continue
		}
		r := Role{Name: b.Mailbox}
		for _, a := range b.Attrs {
			r.Role = cmp.Or(r.Role, roleAttr[a])
		}
		used[r.Role] = true
		out = append(out, r)
	}
	delim := map[string]string{}
	for _, b := range boxes {
		delim[b.Mailbox] = string(b.Delim)
	}
	for i := range out {
		leaf := out[i].Name[strings.LastIndex(out[i].Name, delim[out[i].Name])+1:]
		for _, n := range roleName {
			if out[i].Role == "" && !used[n.role] && n.re.MatchString(leaf) {
				out[i].Role, used[n.role] = n.role, true
			}
		}
	}
	return out, nil
}

// notMail are folders that hold no incoming mail.
var notMail = regexp.MustCompile(`(?i)^(outbox|templates?|notes|chats|snoozed|scheduled|postausgang|vorlagen|notizen|skrzynka nadawcza|szablony|notatki|zaplanowane)$`)

// Filed lists the folders where the user or the provider sorts incoming mail.
// Gmail labels are not folders: the same mail is also in the inbox.
func (s *Session) Filed(not []string) ([]string, error) {
	if s.Gmail() {
		return nil, nil
	}
	return s.UserFolders(not)
}

// UserFolders lists what the user made, also Gmail labels. Folders with a purpose are not in it.
func (s *Session) UserFolders(not []string) ([]string, error) {
	boxes, err := s.list()
	if err != nil {
		return nil, err
	}
	roles, err := s.Roles()
	if err != nil {
		return nil, err
	}
	skip := map[string]bool{}
	for _, n := range not {
		skip[n] = true
	}
	for _, r := range roles {
		skip[r.Name] = skip[r.Name] || r.Role != ""
	}
	special := func(leaf string) bool {
		return notMail.MatchString(leaf) || slices.ContainsFunc(roleName, func(n struct {
			role string
			re   *regexp.Regexp
		}) bool {
			return n.re.MatchString(leaf)
		})
	}
	var out []string
	for _, b := range boxes {
		if b.Mailbox == Inbox || slices.ContainsFunc(b.Attrs, func(a imap.MailboxAttr) bool {
			return a == imap.MailboxAttrNoSelect || a == imap.MailboxAttrNonExistent || a == imap.MailboxAttrFlagged || a == imap.MailboxAttrImportant
		}) {
			continue
		}
		// A folder below the archive or the trash belongs to it.
		parts, at, ok := []string{b.Mailbox}, "", true
		if b.Delim != 0 {
			parts = strings.Split(b.Mailbox, string(b.Delim))
		}
		for i, p := range parts {
			if i > 0 {
				at += string(b.Delim)
			}
			at += p
			ok = ok && !skip[at] && !special(p)
		}
		if ok {
			out = append(out, b.Mailbox)
		}
	}
	return out, nil
}

// Refused reports that the server said no, but the connection still works.
func Refused(err error) bool {
	var e *imap.Error
	return errors.As(err, &e)
}

// TrashFolder finds the trash. It creates nothing.
func (s *Session) TrashFolder() (string, error) {
	roles, err := s.Roles()
	if err != nil {
		return "", err
	}
	for _, r := range roles {
		if r.Role == "trash" {
			return r.Name, nil
		}
	}
	return "", errors.New("this account has no trash folder, so nothing was deleted")
}

// SpamFolder finds the main spam folder for a move.
func (s *Session) SpamFolder(choice string) (string, error) {
	if choice == "-" {
		choice = ""
	}
	names, err := s.SpamFolders(choice)
	if err != nil {
		return "", err
	}
	if len(names) == 0 {
		return "", errors.New("this account has no spam folder, so nothing was moved")
	}
	roles, err := s.Roles()
	for _, r := range roles {
		if r.Role == "spam" && slices.Contains(names, r.Name) {
			return r.Name, err
		}
	}
	return names[0], err
}

// Related finds the mails that belong to a conversation, by the ids in their headers.
func (s *Session) Related(folder string, ids []string) ([]*classify.Msg, error) {
	h := func(k, v string) imap.SearchCriteria {
		return imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: k, Value: v}}}
	}
	// The first id started the conversation, so all replies name it.
	c := h("References", ids[0])
	c = imap.SearchCriteria{Or: [][2]imap.SearchCriteria{{c, h("In-Reply-To", ids[0])}}}
	for _, id := range ids {
		c = imap.SearchCriteria{Or: [][2]imap.SearchCriteria{{c, h("Message-ID", id)}}}
	}
	msgs, _, err := s.matching(folder, &c, 0, 50)
	return msgs, err
}

// Page reads the newest mails of a folder, after an optional search.
func (s *Session) Page(folder, query string, offset, limit int) (msgs []*classify.Msg, total int, err error) {
	c := &imap.SearchCriteria{}
	for _, w := range strings.Fields(query) {
		h := func(k string) imap.SearchCriteria {
			return imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: k, Value: w}}}
		}
		c.Or = append(c.Or, [2]imap.SearchCriteria{h("Subject"), {Or: [][2]imap.SearchCriteria{{h("From"), h("To")}}}})
	}
	return s.matching(folder, c, offset, limit)
}

// Contents searches the text of the mails, then all of each mail. head has only the extra mails.
func (s *Session) Contents(folder string, words []string) (validity uint32, body, head []uint32, err error) {
	s.step()
	d, err := s.c.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return
	}
	if body, err = s.search(&imap.SearchCriteria{Body: words}); err != nil {
		return
	}
	head, err = s.search(&imap.SearchCriteria{Text: words})
	head = slices.DeleteFunc(head, func(u uint32) bool { return slices.Contains(body, u) })
	return d.UIDValidity, body, head, err
}

func (s *Session) matching(folder string, c *imap.SearchCriteria, offset, limit int) (msgs []*classify.Msg, total int, err error) {
	s.step()
	d, err := s.c.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return nil, 0, err
	}
	uids, err := s.search(c)
	if err != nil {
		return nil, 0, err
	}
	slices.Sort(uids)
	slices.Reverse(uids)
	page := uids[min(offset, len(uids)):min(offset+limit, len(uids))]
	if len(page) == 0 {
		return nil, len(uids), nil
	}
	msgs, err = s.Headers(&Box{Validity: d.UIDValidity}, page)
	for _, m := range msgs {
		m.Folder = folder
	}
	slices.SortFunc(msgs, func(a, b *classify.Msg) int { return cmp.Compare(b.UID, a.UID) })
	return msgs, len(uids), err
}

// ToInbox moves mails from the open folder to the inbox.
func (s *Session) ToInbox(uids []uint32, folder string) error {
	all, err := s.isAll(folder)
	if err != nil {
		return err
	}
	if !all {
		_, _, err = s.Transfer(uids, Inbox)
		return err
	}
	s.step()
	_, err = s.c.Copy(uidSet(uids), Inbox).Wait()
	return err
}

func replyInfo(b *Body, e *message.Entity) {
	b.MessageID = strings.Trim(strings.TrimSpace(e.Header.Get("Message-Id")), "<>")
	b.References = e.Header.Get("References")
	b.InReplyTo = strings.Trim(strings.TrimSpace(e.Header.Get("In-Reply-To")), "<>")
	list := func(k string) []string {
		out := []string{}
		as, err := (&mail.AddressParser{WordDecoder: decoder}).ParseList(e.Header.Get(k))
		if err != nil {
			return out
		}
		for _, a := range as {
			if a.Name == "" {
				out = append(out, a.Address)
			} else {
				out = append(out, fmt.Sprintf("%s <%s>", strings.NewReplacer(",", " ", "<", " ", ">", " ", `"`, " ").Replace(clean(a.Name)), a.Address))
			}
		}
		return out
	}
	b.To, b.Cc, b.Bcc = list("To"), list("Cc"), list("Bcc")
	if b.ReplyTo = list("Reply-To"); len(b.ReplyTo) == 0 {
		b.ReplyTo = list("From")
	}
}

var leave = regexp.MustCompile(`(?i)(unsubscri|opt[- ]?out|stop receiving|email preferences|abmelden|abbestellen|austragen|newsletter abbest|wypisz|wypisać|rezygn|zrezygn|désabonn|désinscri|darse de baja|cancelar suscrip|annulla iscri|disiscri|afmelden|uitschrijven)`)

var textLink = regexp.MustCompile(`https?://[^\s<>"]+`)

// findUnsub looks for an unsubscribe link in the text of a mail.
func findUnsub(htm, text string) string {
	if htm != "" {
		z := html.NewTokenizer(strings.NewReader(htm))
		href, label, found := "", "", ""
		for {
			t := z.Next()
			if t == html.ErrorToken {
				break
			}
			tok := z.Token()
			switch {
			case t == html.StartTagToken && tok.Data == "a":
				href, label = "", ""
				for _, a := range tok.Attr {
					if a.Key == "href" {
						href = strings.TrimSpace(a.Val)
					}
				}
			case t == html.TextToken:
				label += tok.Data
			case t == html.EndTagToken && tok.Data == "a":
				if WebLink(href) && (leave.MatchString(label) || leave.MatchString(href)) {
					found = href // the last one is normally in the footer
				}
				href = ""
			}
		}
		return found
	}
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		u := strings.TrimRight(textLink.FindString(lines[i]), ".,;:!?)")
		if u != "" && WebLink(u) && (leave.MatchString(lines[i]) || i > 0 && leave.MatchString(lines[i-1])) {
			return u
		}
	}
	return ""
}

// WebLink accepts absolute http and https links only.
func WebLink(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

// plain turns HTML into text, for replies.
func plain(htm string) string {
	z := html.NewTokenizer(strings.NewReader(htm))
	var b strings.Builder
	skip := 0
	for {
		t := z.Next()
		if t == html.ErrorToken {
			if z.Err() != io.EOF {
				return ""
			}
			break
		}
		tok := z.Token()
		switch t {
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			switch tok.Data {
			case "script", "style", "title":
				if t == html.StartTagToken {
					skip++
				} else if skip > 0 {
					skip--
				}
			case "p", "br", "div", "tr", "li", "h1", "h2", "h3", "h4", "table", "blockquote":
				b.WriteString("\n")
			}
		case html.TextToken:
			if skip == 0 {
				b.WriteString(strings.Join(strings.FieldsFunc(tok.Data, func(r rune) bool { return r == '\n' || r == '\r' || r == '\t' }), " "))
			}
		}
	}
	return strings.TrimSpace(regexp.MustCompile(`\n\s*\n+`).ReplaceAllString(b.String(), "\n\n"))
}

// Doubles lists folders with the name of a purpose, for example "Sent", if another folder has it.
func (s *Session) Doubles() ([]string, error) {
	roles, err := s.Roles()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, r := range roles {
		for _, n := range roleName {
			if r.Role == "" && n.re.MatchString(r.Name) && slices.ContainsFunc(roles, func(x Role) bool { return x.Role == n.role }) {
				out = append(out, r.Name)
			}
		}
	}
	return out, nil
}
