package mailbox

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/emersion/go-imap/v2"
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

func (s *Session) list() ([]*imap.ListData, error) {
	s.step()
	var opt *imap.ListOptions
	if caps := s.c.Caps(); caps.Has(imap.CapSpecialUse) && caps.Has(imap.CapListExtended) {
		opt = &imap.ListOptions{ReturnSpecialUse: true}
	}
	return s.c.List("", "*", opt).Collect()
}

// ArchiveFolder finds the archive of this account, or creates it.
func (s *Session) ArchiveFolder(choice string) (string, error) {
	name, err := s.FindArchive(choice)
	if err != nil || name != "" {
		return name, err
	}
	return s.createArchive()
}

// Exists returns an error if the server has no folder with this name.
func (s *Session) Exists(name string) error {
	boxes, err := s.list()
	if err != nil {
		return err
	}
	for _, listed := range boxes {
		if listed.Mailbox == name {
			return nil
		}
	}
	return fmt.Errorf("the folder %q does not exist", name)
}

// FindArchive returns "" if there is no archive folder yet.
func (s *Session) FindArchive(choice string) (string, error) {
	boxes, err := s.list()
	if err != nil {
		return "", err
	}
	if choice != "" {
		for _, listed := range boxes {
			if listed.Mailbox == choice {
				return choice, nil
			}
		}
		return "", fmt.Errorf("the archive folder %q does not exist", choice)
	}
	for _, attr := range []imap.MailboxAttr{imap.MailboxAttrArchive, imap.MailboxAttrAll} {
		for _, listed := range boxes {
			if slices.Contains(listed.Attrs, attr) {
				return listed.Mailbox, nil
			}
		}
	}
	for _, listed := range boxes {
		name := listed.Mailbox[strings.LastIndex(listed.Mailbox, string(listed.Delim))+1:]
		switch strings.ToLower(name) {
		case RoleArchive, "archives", "archiv", "archiwum", "archivo", "archivio", "archief", "archived":
			if !slices.Contains(listed.Attrs, imap.MailboxAttrNoSelect) {
				return listed.Mailbox, nil
			}
		}
	}
	return "", nil
}

func (s *Session) createArchive() (string, error) {
	boxes, err := s.list()
	if err != nil {
		return "", err
	}
	delim := "."
	if len(boxes) > 0 && boxes[0].Delim != 0 {
		delim = string(boxes[0].Delim)
	}
	s.step()
	if err = s.c.Create("Archive", nil).Wait(); err == nil {
		return "Archive", nil
	}
	// Some servers allow new folders only below INBOX.
	name := "INBOX" + delim + "Archive"
	if err2 := s.c.Create(name, nil).Wait(); err2 != nil {
		return "", fmt.Errorf("cannot create an archive folder: %w", err)
	}
	return name, nil
}

// isAll reports a folder that holds every mail, such as Gmail "All Mail".
func (s *Session) isAll(folder string) (bool, error) {
	boxes, err := s.list()
	for _, listed := range boxes {
		if listed.Mailbox == folder {
			return slices.Contains(listed.Attrs, imap.MailboxAttrAll), err
		}
	}
	return false, err
}

var (
	spamName = regexp.MustCompile(`(?i)(spam|junk|bulk|unerwünscht|niechcian|śmieci|smieci|indésirable|indesiderata|no deseado|ongewenst|нежелат|quarant|kwarantann)`)
	hamName  = regexp.MustCompile(`(?i)(no|not|kein|nie|false)[-_ ]?(spam|junk)|\bham\b`)
)

// SpamFolders lists the spam folders. Names differ per provider, and some
// servers have more than one. A choice of the user wins.
func (s *Session) SpamFolders(choice string) ([]string, error) {
	if choice == "-" {
		return nil, nil
	}
	boxes, err := s.list()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, listed := range boxes {
		if slices.Contains(listed.Attrs, imap.MailboxAttrNoSelect) || listed.Mailbox == Inbox {
			continue
		}
		leaf := listed.Mailbox[strings.LastIndex(listed.Mailbox, string(listed.Delim))+1:]
		auto := slices.Contains(listed.Attrs, imap.MailboxAttrJunk) || spamName.MatchString(leaf) && !hamName.MatchString(leaf)
		if choice == "" && auto || choice != "" && slices.Contains(strings.Split(choice, "\n"), listed.Mailbox) {
			out = append(out, listed.Mailbox)
		}
	}
	return out, nil
}

// Folders lists all folders that can hold mail, except the inbox.
func (s *Session) Folders() ([]string, error) {
	boxes, err := s.list()
	out := []string{}
	for _, listed := range boxes {
		if !slices.Contains(listed.Attrs, imap.MailboxAttrNoSelect) && listed.Mailbox != Inbox {
			out = append(out, listed.Mailbox)
		}
	}
	return out, err
}
