// Package mailbox talks to one IMAP account.
package mailbox

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"golang.org/x/net/html/charset"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/pattern"
)

const (
	aliveTime = 5 * time.Second
)

const (
	stepTimeout = 3 * time.Minute
	Chunk       = 200
)

// How a connection is made safe.
const (
	TLS      = "tls"
	StartTLS = "starttls"
)

// Config names the only server a session may connect to.
type Config struct {
	Host     string
	Port     int
	Security string // tls, starttls, or insecure (demo and tests only)
	Username string
	Password string
	OnMail   func() // only for Watch
}

type Session struct {
	c        *imapclient.Client
	timer    *time.Timer
	watching atomic.Bool
}

var decoder = &mime.WordDecoder{CharsetReader: charset.NewReaderLabel}

// ErrLogin means that the server refused the user or the password.
var ErrLogin = errors.New("login failed")

// ErrDropped means that the connection broke during the login. The password can be good.
var ErrDropped = errors.New("the mail server closed the connection during the login. The app tries again at the next scan")

// pauses are the waits before a new try. Some servers drop logins that come too fast.
var pauses = []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second}

// Open connects and logs in. It tries again only if the connection broke.
func Open(cfg Config) (*Session, error) {
	session, err := open(cfg)
	for _, wait := range pauses {
		if !errors.Is(err, ErrDropped) {
			break
		}
		time.Sleep(wait)
		session, err = open(cfg)
	}
	return session, err
}

func open(cfg Config) (*Session, error) {
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	var client *imapclient.Client
	var err error
	session := &Session{}
	opt := session.options(cfg.OnMail)
	switch cfg.Security {
	case TLS:
		client, err = imapclient.DialTLS(addr, opt)
	case StartTLS:
		client, err = imapclient.DialStartTLS(addr, opt)
	case "insecure":
		client, err = imapclient.DialInsecure(addr, opt)
	default:
		return nil, fmt.Errorf("unknown connection security %q", cfg.Security)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot connect to %s: %w", addr, err)
	}
	// Closing the connection releases a call that waits for a dead server.
	session.c, session.timer = client, time.AfterFunc(stepTimeout, func() { client.Close() })
	if err := client.Login(cfg.Username, cfg.Password).Wait(); err != nil {
		session.Close()
		if answer := new(imap.Error); !errors.As(err, &answer) {
			return nil, ErrDropped // no answer from the server, so the password is not refused
		}
		return nil, fmt.Errorf("%w: %w", ErrLogin, err)
	}
	return session, nil
}

func (s *Session) step() { s.timer.Reset(stepTimeout) }

// Cut ends the connection now, without a LOGOUT, so a waiting call returns.
func (s *Session) Cut() { s.c.Close() }

// Alive asks an open connection for an answer.
func (s *Session) Alive() bool {
	s.step()
	late := time.AfterFunc(aliveTime, func() { s.c.Close() })
	defer late.Stop()
	return s.c.Noop().Wait() == nil
}

// Close says LOGOUT first. Else some servers count the connection as open for a while.
func (s *Session) Close() {
	s.timer.Stop()
	late := time.AfterFunc(time.Second, func() { s.c.Close() })
	defer late.Stop()
	if s.c.State() != imap.ConnStateLogout {
		_ = s.c.Logout().Wait() // the connection closes next in any case
	}
	s.c.Close()
}

// ErrUnsafe means the server can not move mail without a risk of loss.
var ErrUnsafe = errors.New("this server supports neither MOVE nor UIDPLUS, so a safe move is not possible")

func (s *Session) CanMove() error {
	if caps := s.c.Caps(); caps.Has(imap.CapMove) || caps.Has(imap.CapUIDPlus) {
		return nil
	}
	return ErrUnsafe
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

func (s *Session) search(criteria *imap.SearchCriteria) ([]uint32, error) {
	s.step()
	found, err := s.c.UIDSearch(criteria, nil).Wait()
	if err != nil {
		return nil, err
	}
	var out []uint32
	for _, uid := range found.AllUIDs() {
		out = append(out, uint32(uid))
	}
	return out, nil
}

// Box is the content of the inbox at one moment.
type Box struct {
	Validity           uint32
	UIDs               []uint32
	All, Flagged, Seen map[uint32]bool
}

const Inbox = "INBOX"

func (s *Session) Inbox(readOnly bool) (*Box, error) { return s.Folder(Inbox, readOnly) }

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

// Folder opens a folder and lists its mails. It changes nothing.
func (s *Session) Folder(name string, readOnly bool) (*Box, error) {
	s.step()
	selected, err := s.c.Select(name, &imap.SelectOptions{ReadOnly: readOnly}).Wait()
	if err != nil {
		return nil, err
	}
	all, err := s.search(&imap.SearchCriteria{})
	if err != nil {
		return nil, err
	}
	starred, err := s.search(&imap.SearchCriteria{Flag: []imap.Flag{imap.FlagFlagged}})
	if err != nil {
		return nil, err
	}
	seen, err := s.search(&imap.SearchCriteria{Flag: []imap.Flag{imap.FlagSeen}})
	return &Box{selected.UIDValidity, all, toSet(all), toSet(starred), toSet(seen)}, err
}

func toSet(uids []uint32) map[uint32]bool {
	set := map[uint32]bool{}
	for _, uid := range uids {
		set[uid] = true
	}
	return set
}

func uidSet(uids []uint32) imap.UIDSet {
	var set imap.UIDSet
	for _, uid := range uids {
		set.AddNum(imap.UID(uid))
	}
	return set
}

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

// Transfer moves mails out of the open folder and maps old to new UIDs.
// The library fallback for MOVE deletes mails even if the copy fails.
func (s *Session) Transfer(uids []uint32, folder string) (destValid uint32, dest map[uint32]uint32, err error) {
	if err := s.CanMove(); err != nil {
		return 0, nil, err
	}
	s.step()
	set := uidSet(uids)
	if s.c.Caps().Has(imap.CapMove) {
		moved, err := s.c.Move(set, folder).Wait()
		if err != nil {
			return 0, nil, err
		}
		return moved.UIDValidity, pair(moved.SourceUIDs, moved.DestUIDs), nil
	}
	result, err := s.c.Copy(set, folder).Wait()
	if err != nil {
		return 0, nil, err
	}
	// COPYUID proves which mails have a copy. Only those leave the inbox.
	dest = pair(result.SourceUIDs, result.DestUIDs)
	var copied []uint32
	for source := range dest {
		copied = append(copied, source)
	}
	if len(copied) == 0 {
		return 0, nil, errors.New("the server did not confirm the copy, so the mails stay in place")
	}
	set = uidSet(copied)
	if err := s.c.Store(set, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close(); err != nil {
		return 0, nil, err
	}
	if err := s.c.UIDExpunge(set).Close(); err != nil {
		return 0, nil, err
	}
	return result.UIDValidity, dest, nil
}

func pair(src, dst imap.NumSet) map[uint32]uint32 {
	pairs := map[uint32]uint32{}
	uids, ok1 := src.(imap.UIDSet)
	target, ok2 := dst.(imap.UIDSet)
	if !ok1 || !ok2 {
		return pairs
	}
	from, ok1 := uids.Nums()
	into, ok2 := target.Nums()
	if ok1 && ok2 && len(from) == len(into) {
		for i := range from {
			pairs[uint32(from[i])] = uint32(into[i])
		}
	}
	return pairs
}

// Item is one archived mail to put back.
type Item struct {
	MessageID string
	Validity  uint32
	UID       uint32
}

func (s *Session) messageIDs(uids []uint32) (map[uint32]string, error) {
	out := map[uint32]string{}
	for chunk := range slices.Chunk(uids, Chunk) {
		msgs, err := s.Headers(&Box{}, chunk)
		if err != nil {
			return nil, err
		}
		for _, msg := range msgs {
			out[msg.UID] = msg.MessageID
		}
	}
	return out, nil
}

// find locates a mail by its exact Message-ID.
func (s *Session) find(id string) (uint32, error) {
	uids, err := s.search(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: id}}})
	if err != nil || len(uids) == 0 {
		return 0, err
	}
	ids, err := s.messageIDs(uids)
	for _, uid := range uids {
		if ids[uid] == id {
			return uid, err
		}
	}
	return 0, err
}

// Restore puts mails back in the folder "to". It reports the result per item.
func (s *Session) Restore(folder, to string, items []Item) (ok []bool, err error) {
	ok = make([]bool, len(items))
	if err := s.CanMove(); err != nil {
		return ok, err
	}
	all, err := s.isAll(folder)
	if err != nil {
		return ok, err
	}
	places, uids, absent, err := s.locate(folder, items)
	if err != nil {
		return ok, err
	}
	for chunk := range slices.Chunk(uids, Chunk) {
		if all {
			// "All Mail" keeps every mail, so a copy only adds the inbox label.
			s.step()
			_, err = s.c.Copy(uidSet(chunk), to).Wait()
		} else {
			_, _, err = s.Transfer(chunk, to)
		}
		if err != nil {
			return ok, err
		}
		for _, uid := range chunk {
			ok[places[uid]] = true
		}
	}
	if len(absent) == 0 {
		return ok, nil
	}
	// A mail that the user already moved back counts as restored.
	s.step()
	if _, err = s.c.Select(to, &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
		return ok, err
	}
	for _, i := range absent {
		uid, err := s.find(items[i].MessageID)
		if err != nil {
			return ok, err
		}
		ok[i] = uid != 0
	}
	return ok, nil
}

// locate finds the mails in a folder by their number, or by their id if the number is not right any more.
func (s *Session) locate(folder string, items []Item) (places map[uint32]int, uids []uint32, absent []int, err error) {
	s.step()
	box, err := s.c.Select(folder, nil).Wait()
	if err != nil {
		return nil, nil, nil, err
	}
	var known []uint32
	for _, item := range items {
		if item.UID != 0 && item.Validity == box.UIDValidity {
			known = append(known, item.UID)
		}
	}
	ids, err := s.messageIDs(known)
	if err != nil {
		return nil, nil, nil, err
	}
	places = map[uint32]int{}
	for i, item := range items {
		uid := item.UID
		if uid == 0 || item.Validity != box.UIDValidity || ids[uid] != item.MessageID {
			if uid, err = s.find(item.MessageID); err != nil {
				return nil, nil, nil, err
			}
		}
		if _, isTaken := places[uid]; uid == 0 || isTaken {
			absent = append(absent, i)
			continue
		}
		places[uid] = i
		uids = append(uids, uid)
	}
	return places, uids, absent, nil
}
