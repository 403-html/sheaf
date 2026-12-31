// Package mailbox talks to one IMAP account.
package mailbox

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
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
	stepTimeout = 3 * time.Minute
	Chunk       = 200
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

var decoder = &mime.WordDecoder{CharsetReader: func(label string, r io.Reader) (io.Reader, error) { return charset.NewReaderLabel(label, r) }}

// ErrLogin means that the server refused the user or the password.
var ErrLogin = errors.New("login failed")

// ErrDropped means that the connection broke during the login. The password can be good.
var ErrDropped = errors.New("the mail server closed the connection during the login. The app tries again at the next scan")

// pauses are the waits before a new try. Some servers drop logins that come too fast.
var pauses = []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second}

// Open connects and logs in. It tries again only if the connection broke.
func Open(cfg Config) (*Session, error) {
	s, err := open(cfg)
	for _, wait := range pauses {
		if !errors.Is(err, ErrDropped) {
			break
		}
		time.Sleep(wait)
		s, err = open(cfg)
	}
	return s, err
}

func open(cfg Config) (*Session, error) {
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	var c *imapclient.Client
	var err error
	s := &Session{}
	opt := s.options(cfg.OnMail)
	switch cfg.Security {
	case "tls":
		c, err = imapclient.DialTLS(addr, opt)
	case "starttls":
		c, err = imapclient.DialStartTLS(addr, opt)
	case "insecure":
		c, err = imapclient.DialInsecure(addr, opt)
	default:
		return nil, fmt.Errorf("unknown connection security %q", cfg.Security)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot connect to %s: %w", addr, err)
	}
	// Closing the connection releases a call that waits for a dead server.
	s.c, s.timer = c, time.AfterFunc(stepTimeout, func() { c.Close() })
	if err := c.Login(cfg.Username, cfg.Password).Wait(); err != nil {
		s.Close()
		if answer := new(imap.Error); !errors.As(err, &answer) {
			return nil, ErrDropped // no answer from the server, so the password is not refused
		}
		return nil, fmt.Errorf("%w: %w", ErrLogin, err)
	}
	return s, nil
}

func (s *Session) step() { s.timer.Reset(stepTimeout) }

// Cut ends the connection now, without a LOGOUT, so a waiting call returns.
func (s *Session) Cut() { s.c.Close() }

// Alive asks an open connection for an answer.
func (s *Session) Alive() bool {
	s.step()
	late := time.AfterFunc(5*time.Second, func() { s.c.Close() })
	defer late.Stop()
	return s.c.Noop().Wait() == nil
}

// Close says LOGOUT first. Else some servers count the connection as open for a while.
func (s *Session) Close() {
	s.timer.Stop()
	late := time.AfterFunc(time.Second, func() { s.c.Close() })
	defer late.Stop()
	if s.c.State() != imap.ConnStateLogout {
		s.c.Logout().Wait()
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
	for _, b := range boxes {
		if b.Mailbox == name {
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
		for _, b := range boxes {
			if b.Mailbox == choice {
				return choice, nil
			}
		}
		return "", fmt.Errorf("the archive folder %q does not exist", choice)
	}
	for _, attr := range []imap.MailboxAttr{imap.MailboxAttrArchive, imap.MailboxAttrAll} {
		for _, b := range boxes {
			if slices.Contains(b.Attrs, attr) {
				return b.Mailbox, nil
			}
		}
	}
	for _, b := range boxes {
		name := b.Mailbox[strings.LastIndex(b.Mailbox, string(b.Delim))+1:]
		switch strings.ToLower(name) {
		case "archive", "archives", "archiv", "archiwum", "archivo", "archivio", "archief", "archived":
			if !slices.Contains(b.Attrs, imap.MailboxAttrNoSelect) {
				return b.Mailbox, nil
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
	for _, b := range boxes {
		if b.Mailbox == folder {
			return slices.Contains(b.Attrs, imap.MailboxAttrAll), err
		}
	}
	return false, err
}

func (s *Session) search(c *imap.SearchCriteria) ([]uint32, error) {
	s.step()
	d, err := s.c.UIDSearch(c, nil).Wait()
	if err != nil {
		return nil, err
	}
	var out []uint32
	for _, u := range d.AllUIDs() {
		out = append(out, uint32(u))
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
	for _, b := range boxes {
		if slices.Contains(b.Attrs, imap.MailboxAttrNoSelect) || b.Mailbox == Inbox {
			continue
		}
		leaf := b.Mailbox[strings.LastIndex(b.Mailbox, string(b.Delim))+1:]
		auto := slices.Contains(b.Attrs, imap.MailboxAttrJunk) || spamName.MatchString(leaf) && !hamName.MatchString(leaf)
		if choice == "" && auto || choice != "" && slices.Contains(strings.Split(choice, "\n"), b.Mailbox) {
			out = append(out, b.Mailbox)
		}
	}
	return out, nil
}

// Folders lists all folders that can hold mail, except the inbox.
func (s *Session) Folders() ([]string, error) {
	boxes, err := s.list()
	out := []string{}
	for _, b := range boxes {
		if !slices.Contains(b.Attrs, imap.MailboxAttrNoSelect) && b.Mailbox != Inbox {
			out = append(out, b.Mailbox)
		}
	}
	return out, err
}

// Folder opens a folder and lists its mails. It changes nothing.
func (s *Session) Folder(name string, readOnly bool) (*Box, error) {
	s.step()
	d, err := s.c.Select(name, &imap.SelectOptions{ReadOnly: readOnly}).Wait()
	if err != nil {
		return nil, err
	}
	all, err := s.search(&imap.SearchCriteria{})
	if err != nil {
		return nil, err
	}
	fl, err := s.search(&imap.SearchCriteria{Flag: []imap.Flag{imap.FlagFlagged}})
	if err != nil {
		return nil, err
	}
	seen, err := s.search(&imap.SearchCriteria{Flag: []imap.Flag{imap.FlagSeen}})
	return &Box{d.UIDValidity, all, toSet(all), toSet(fl), toSet(seen)}, err
}

func toSet(uids []uint32) map[uint32]bool {
	m := map[uint32]bool{}
	for _, u := range uids {
		m[u] = true
	}
	return m
}

func uidSet(uids []uint32) imap.UIDSet {
	var set imap.UIDSet
	for _, u := range uids {
		set.AddNum(imap.UID(u))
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
	for _, b := range bufs {
		if len(b.BodySection) == 0 {
			continue
		}
		m, ham := ParseHeader(b.BodySection[0].Bytes), false
		u := uint32(b.UID)
		m.UIDValidity, m.UID, m.Date, m.Flagged, m.Seen = box.Validity, u, b.InternalDate.Unix(), slices.Contains(b.Flags, imap.FlagFlagged), slices.Contains(b.Flags, imap.FlagSeen)
		for _, f := range b.Flags {
			switch strings.ToLower(string(f)) {
			case "$junk", "junk":
				m.SpamFlag = true
			case "$notjunk", "notjunk", "nonjunk":
				ham = true
			}
		}
		m.SpamFlag = m.SpamFlag && !ham // you, or another mail app, said that it is good
		out = append(out, m)
	}
	return out, nil
}

// spamMark knows the headers of common spam filters.
func spamMark(h mail.Header) bool {
	low := func(k string) string { return strings.ToLower(strings.TrimSpace(h.Get(k))) }
	for _, k := range []string{"X-Spam-Flag", "X-Spam-Status", "X-Spam", "X-Barracuda-Spam-Status", "X-Barracuda-Spam-Flag", "X-OVH-SPAMSTATE", "X-DSPAM-Result", "X-Bogosity"} {
		if spamYes.MatchString(low(k)) {
			return true
		}
	}
	switch low("X-Rspamd-Action") {
	case "reject", "add header", "rewrite subject", "quarantine":
		return true
	}
	g := low("X-GMX-Antispam")
	return strings.HasPrefix(low("X-Spam-Level"), "*****") || strings.HasPrefix(low("X-Spamd-Bar"), "+++++") ||
		highSCL.MatchString(low("X-Forefront-Antispam-Report")) || low("X-Yandex-Spam") == "4" || g != "" && g[0] >= '1' && g[0] <= '9'
}

var spamYes = regexp.MustCompile(`^(yes|true|v?spam)\b`)

var highSCL = regexp.MustCompile(`(^|;)\s*scl:[5-9]`) // Microsoft spam level

var bareFrom = regexp.MustCompile(`^([^<>]*)<([^<>@\s]+@[^<>@\s]+)>\s*$`)

// ParseHeader reads the facts from raw header lines.
func ParseHeader(raw []byte) *classify.Msg {
	m := &classify.Msg{}
	pm, err := mail.ReadMessage(bytes.NewReader(append(bytes.TrimRight(raw, "\r\n"), "\r\n\r\n"...)))
	if err != nil {
		m.ManyFrom = true
		return m
	}
	h := pm.Header
	m.Subject = decode(h.Get("Subject"))
	m.MessageID = strings.Trim(strings.TrimSpace(h.Get("Message-ID")), "<>")
	m.ListUnsub, m.ListPost = h.Get("List-Unsubscribe") != "", h.Get("List-Post") != "" && !strings.EqualFold(h.Get("List-Post"), "NO")
	m.Auto = strings.ToLower(h.Get("Auto-Submitted"))
	if m.Auto == "" || m.Auto == "no" {
		m.Auto = strings.ToLower(h.Get("Precedence"))
	}
	m.Unsub = clean(h.Get("List-Unsubscribe"))
	m.UnsubPost = strings.EqualFold(strings.TrimSpace(h.Get("List-Unsubscribe-Post")), "List-Unsubscribe=One-Click")
	if to, err := (&mail.AddressParser{WordDecoder: decoder}).ParseList(h.Get("To")); err == nil {
		var names []string
		for _, t := range to {
			names = append(names, clean(cmp.Or(t.Name, t.Address)))
		}
		m.To = strings.Join(names, ", ")
	}
	// Only the first header comes from the receiving server.
	m.DMARCFail = strings.Contains(strings.ToLower(h.Get("Authentication-Results")), "dmarc=fail")
	m.AuthPass = strings.Contains(strings.ToLower(h.Get("Authentication-Results")), "dmarc=pass")

	m.SpamFlag = spamMark(h) || pattern.SpamTag(m.Subject)

	from := h["From"]
	if len(from) != 1 {
		m.ManyFrom = true
	}
	if len(from) > 0 {
		list, err := (&mail.AddressParser{WordDecoder: decoder}).ParseList(from[0])
		if err == nil && len(list) > 0 {
			m.FromName, m.FromAddr = decode(list[0].Name), strings.ToLower(clean(list[0].Address))
			m.ManyFrom = m.ManyFrom || len(list) > 1
		} else if p := bareFrom.FindStringSubmatch(from[0]); p != nil {
			// Many senders forget the quotes, as in: Foo, Inc. <a@b.c>
			m.FromName, m.FromAddr = strings.Trim(decode(p[1]), `" `), strings.ToLower(p[2])
		} else {
			m.FromName, m.ManyFrom = decode(from[0]), true
		}
	}
	return m
}

func decode(s string) string {
	if d, err := decoder.DecodeHeader(s); err == nil {
		s = d
	}
	return clean(s)
}

func clean(s string) string {
	return strings.Join(strings.Fields(strings.ToValidUTF8(s, "\uFFFD")), " ")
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
		d, err := s.c.Move(set, folder).Wait()
		if err != nil {
			return 0, nil, err
		}
		return d.UIDValidity, pair(d.SourceUIDs, d.DestUIDs), nil
	}
	d, err := s.c.Copy(set, folder).Wait()
	if err != nil {
		return 0, nil, err
	}
	// COPYUID proves which mails have a copy. Only those leave the inbox.
	dest = pair(d.SourceUIDs, d.DestUIDs)
	var copied []uint32
	for u := range dest {
		copied = append(copied, u)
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
	return d.UIDValidity, dest, nil
}

func pair(src, dst imap.NumSet) map[uint32]uint32 {
	m := map[uint32]uint32{}
	a, ok1 := src.(imap.UIDSet)
	b, ok2 := dst.(imap.UIDSet)
	if !ok1 || !ok2 {
		return m
	}
	x, ok1 := a.Nums()
	y, ok2 := b.Nums()
	if ok1 && ok2 && len(x) == len(y) {
		for i := range x {
			m[uint32(x[i])] = uint32(y[i])
		}
	}
	return m
}

// Item is one archived mail to put back.
type Item struct {
	MessageID string
	Validity  uint32
	UID       uint32
}

func (s *Session) messageIDs(uids []uint32) (map[uint32]string, error) {
	out := map[uint32]string{}
	for c := range slices.Chunk(uids, Chunk) {
		msgs, err := s.Headers(&Box{}, c)
		if err != nil {
			return nil, err
		}
		for _, m := range msgs {
			out[m.UID] = m.MessageID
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
	for _, u := range uids {
		if ids[u] == id {
			return u, err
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
	s.step()
	box, err := s.c.Select(folder, nil).Wait()
	if err != nil {
		return ok, err
	}
	var known []uint32
	for _, it := range items {
		if it.UID != 0 && it.Validity == box.UIDValidity {
			known = append(known, it.UID)
		}
	}
	ids, err := s.messageIDs(known)
	if err != nil {
		return ok, err
	}
	at := map[uint32]int{}
	var uids []uint32
	var absent []int
	for i, it := range items {
		u := it.UID
		if u == 0 || it.Validity != box.UIDValidity || ids[u] != it.MessageID {
			if u, err = s.find(it.MessageID); err != nil {
				return ok, err
			}
		}
		if _, dup := at[u]; u == 0 || dup {
			absent = append(absent, i)
			continue
		}
		at[u] = i
		uids = append(uids, u)
	}
	for c := range slices.Chunk(uids, Chunk) {
		if all {
			// "All Mail" keeps every mail, so a copy only adds the inbox label.
			s.step()
			_, err = s.c.Copy(uidSet(c), to).Wait()
		} else {
			_, _, err = s.Transfer(c, to)
		}
		if err != nil {
			return ok, err
		}
		for _, u := range c {
			ok[at[u]] = true
		}
	}
	// A mail that the user already moved back counts as restored.
	if len(absent) > 0 {
		s.step()
		if _, err = s.c.Select(to, &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
			return ok, err
		}
		for _, i := range absent {
			u, err := s.find(items[i].MessageID)
			if err != nil {
				return ok, err
			}
			ok[i] = u != 0
		}
	}
	return ok, nil
}
