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

const (
	threadMails = 50 // from one folder
)

// The roles of folders.
const (
	RoleSent    = "sent"
	RoleDrafts  = "drafts"
	RoleTrash   = "trash"
	RoleArchive = "archive"
	RoleSpam    = "spam"
)

var roleAttr = map[imap.MailboxAttr]string{imap.MailboxAttrSent: RoleSent, imap.MailboxAttrDrafts: RoleDrafts, imap.MailboxAttrTrash: RoleTrash,
	imap.MailboxAttrArchive: RoleArchive, imap.MailboxAttrAll: RoleArchive, imap.MailboxAttrJunk: RoleSpam}

var roleName = []struct {
	role string
	re   *regexp.Regexp
}{
	{RoleSent, regexp.MustCompile(`(?i)^(sent|sent (items|messages|mail)|gesendet.*|wysłane|elementy wysłane|envoyés|enviados|posta inviata|verzonden.*)$`)},
	{RoleDrafts, regexp.MustCompile(`(?i)^(drafts?|entwürfe|szkice|kopie robocze|brouillons|borradores|bozze|concepten)$`)},
	{RoleArchive, regexp.MustCompile(`(?i)^(archives?|archiv|archiwum|archivo|archivio|archief|archived)$`)},
	{RoleTrash, regexp.MustCompile(`(?i)^(trash|bin|deleted( (items|messages))?|papierkorb|gelöscht.*|kosz|elementy usunięte|corbeille|papelera|cestino|prullenbak)$`)},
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
	for _, listed := range boxes {
		if slices.Contains(listed.Attrs, imap.MailboxAttrNoSelect) || listed.Mailbox == Inbox {
			continue
		}
		role := Role{Name: listed.Mailbox}
		for _, attr := range listed.Attrs {
			role.Role = cmp.Or(role.Role, roleAttr[attr])
		}
		used[role.Role] = true
		out = append(out, role)
	}
	delim := map[string]string{}
	for _, listed := range boxes {
		delim[listed.Mailbox] = string(listed.Delim)
	}
	for i := range out {
		leaf := out[i].Name[strings.LastIndex(out[i].Name, delim[out[i].Name])+1:]
		for _, known := range roleName {
			if out[i].Role == "" && !used[known.role] && known.re.MatchString(leaf) {
				out[i].Role, used[known.role] = known.role, true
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
	for _, name := range not {
		skip[name] = true
	}
	for _, role := range roles {
		skip[role.Name] = skip[role.Name] || role.Role != ""
	}
	var out []string
	for _, listed := range boxes {
		if listed.Mailbox != Inbox && !slices.ContainsFunc(listed.Attrs, isOdd) && !hasPurpose(listed, skip) {
			out = append(out, listed.Mailbox)
		}
	}
	return out, nil
}

// isOdd is a mark of a folder that has no own mail.
func isOdd(attr imap.MailboxAttr) bool {
	return attr == imap.MailboxAttrNoSelect || attr == imap.MailboxAttrNonExistent || attr == imap.MailboxAttrFlagged || attr == imap.MailboxAttrImportant
}

// hasPurpose also looks at the parents: a folder below the archive or the trash belongs to it.
func hasPurpose(listed *imap.ListData, skip map[string]bool) bool {
	parts := []string{listed.Mailbox}
	if listed.Delim != 0 {
		parts = strings.Split(listed.Mailbox, string(listed.Delim))
	}
	for i, part := range parts {
		if skip[strings.Join(parts[:i+1], string(listed.Delim))] || notMail.MatchString(part) || roleByName(part) != "" {
			return true
		}
	}
	return false
}

func roleByName(leaf string) string {
	for _, known := range roleName {
		if known.re.MatchString(leaf) {
			return known.role
		}
	}
	return ""
}

// Refused reports that the server said no, but the connection still works.
func Refused(err error) bool {
	var refusal *imap.Error
	return errors.As(err, &refusal)
}

// TrashFolder finds the trash. It creates nothing.
func (s *Session) TrashFolder() (string, error) {
	roles, err := s.Roles()
	if err != nil {
		return "", err
	}
	for _, role := range roles {
		if role.Role == RoleTrash {
			return role.Name, nil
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
	for _, role := range roles {
		if role.Role == RoleSpam && slices.Contains(names, role.Name) {
			return role.Name, err
		}
	}
	return names[0], err
}

// Related finds the mails that belong to a conversation, by the ids in their headers.
func (s *Session) Related(folder string, ids []string) ([]*classify.Msg, error) {
	byHeader := func(key, value string) imap.SearchCriteria {
		return imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: key, Value: value}}}
	}
	// The first id started the conversation, so all replies name it.
	criteria := byHeader("References", ids[0])
	criteria = imap.SearchCriteria{Or: [][2]imap.SearchCriteria{{criteria, byHeader("In-Reply-To", ids[0])}}}
	for _, id := range ids {
		criteria = imap.SearchCriteria{Or: [][2]imap.SearchCriteria{{criteria, byHeader("Message-ID", id)}}}
	}
	msgs, _, err := s.matching(folder, &criteria, 0, threadMails)
	return msgs, err
}

// Page reads the newest mails of a folder, after an optional search.
func (s *Session) Page(folder, query string, offset, limit int) (msgs []*classify.Msg, total int, err error) {
	criteria := &imap.SearchCriteria{}
	for _, word := range strings.Fields(query) {
		byHeader := func(key string) imap.SearchCriteria {
			return imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: key, Value: word}}}
		}
		criteria.Or = append(criteria.Or, [2]imap.SearchCriteria{byHeader("Subject"), {Or: [][2]imap.SearchCriteria{{byHeader("From"), byHeader("To")}}}})
	}
	return s.matching(folder, criteria, offset, limit)
}

// Contents searches the text of the mails, then all of each mail. head has only the extra mails.
func (s *Session) Contents(folder string, words []string) (validity uint32, body, head []uint32, err error) {
	s.step()
	selected, err := s.c.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return
	}
	if body, err = s.search(&imap.SearchCriteria{Body: words}); err != nil {
		return
	}
	head, err = s.search(&imap.SearchCriteria{Text: words})
	head = slices.DeleteFunc(head, func(uid uint32) bool { return slices.Contains(body, uid) })
	return selected.UIDValidity, body, head, err
}

func (s *Session) matching(folder string, criteria *imap.SearchCriteria, offset, limit int) (msgs []*classify.Msg, total int, err error) {
	s.step()
	selected, err := s.c.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return nil, 0, err
	}
	uids, err := s.search(criteria)
	if err != nil {
		return nil, 0, err
	}
	slices.Sort(uids)
	slices.Reverse(uids)
	page := uids[min(offset, len(uids)):min(offset+limit, len(uids))]
	if len(page) == 0 {
		return nil, len(uids), nil
	}
	msgs, err = s.Headers(&Box{Validity: selected.UIDValidity}, page)
	for _, msg := range msgs {
		msg.Folder = folder
	}
	slices.SortFunc(msgs, func(msg, sent *classify.Msg) int { return cmp.Compare(sent.UID, msg.UID) })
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

var leave = regexp.MustCompile(`(?i)(unsubscri|opt[- ]?out|stop receiving|email preferences|abmelden|abbestellen|austragen|newsletter abbest|wypisz|wypisać|rezygn|zrezygn|désabonn|désinscri|darse de baja|cancelar suscrip|annulla iscri|disiscri|afmelden|uitschrijven)`)

var textLink = regexp.MustCompile(`https?://[^\s<>"]+`)

// findUnsub looks for an unsubscribe link in the text of a mail.
func findUnsub(htm, text string) string {
	if htm != "" {
		return unsubInHTML(htm)
	}
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		address := strings.TrimRight(textLink.FindString(lines[i]), ".,;:!?)")
		if address != "" && WebLink(address) && (leave.MatchString(lines[i]) || i > 0 && leave.MatchString(lines[i-1])) {
			return address
		}
	}
	return ""
}

func unsubInHTML(htm string) (found string) {
	href, label := "", ""
	tokens := html.NewTokenizer(strings.NewReader(htm))
	for kind := tokens.Next(); kind != html.ErrorToken; kind = tokens.Next() {
		token := tokens.Token()
		isLink := token.Data == "a"
		switch {
		case kind == html.StartTagToken && isLink:
			href, label = strings.TrimSpace(attrOf(token.Attr, "href")), ""
		case kind == html.TextToken:
			label += token.Data
		case kind == html.EndTagToken && isLink:
			if WebLink(href) && (leave.MatchString(label) || leave.MatchString(href)) {
				found = href // the last one is normally in the footer
			}
			href = ""
		}
	}
	return found
}

func attrOf(list []html.Attribute, key string) string {
	i := slices.IndexFunc(list, func(attr html.Attribute) bool { return attr.Key == key })
	if i < 0 {
		return ""
	}
	return list[i].Val
}

// WebLink accepts absolute http and https links only.
func WebLink(target string) bool {
	address, err := url.Parse(target)
	return err == nil && (address.Scheme == "https" || address.Scheme == "http") && address.Host != ""
}

// plain turns HTML into text, for replies.
func plain(htm string) string {
	tokens := html.NewTokenizer(strings.NewReader(htm))
	var builder strings.Builder
	skip := 0
	for {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			if !errors.Is(tokens.Err(), io.EOF) {
				return ""
			}
			break
		}
		tok := tokens.Token()
		switch kind {
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			switch tok.Data {
			case "script", "style", "title":
				if kind == html.StartTagToken {
					skip++
				} else if skip > 0 {
					skip--
				}
			case "p", "br", "div", "tr", "li", "h1", "h2", "h3", "h4", "table", "blockquote":
				builder.WriteString("\n")
			}
		case html.TextToken:
			if skip == 0 {
				builder.WriteString(strings.Join(strings.FieldsFunc(tok.Data, func(char rune) bool { return char == '\n' || char == '\r' || char == '\t' }), " "))
			}
		}
	}
	return strings.TrimSpace(regexp.MustCompile(`\n\s*\n+`).ReplaceAllString(builder.String(), "\n\n"))
}

// Doubles lists folders with the name of a purpose, for example "Sent", if another folder has it.
func (s *Session) Doubles() ([]string, error) {
	roles, err := s.Roles()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, role := range roles {
		for _, known := range roleName {
			if role.Role == "" && known.re.MatchString(role.Name) && slices.ContainsFunc(roles, func(other Role) bool { return other.Role == known.role }) {
				out = append(out, role.Name)
			}
		}
	}
	return out, nil
}
