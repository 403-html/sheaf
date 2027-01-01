package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/emersion/go-message/mail"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

// ---- other folders ----

// live holds the mails of other folders that are on screen.
type live struct {
	mu    sync.Mutex
	next  int64
	ids   map[string]int64
	items map[int64]*Item
}

const liveBase = 1 << 40 // far above the database IDs

func (l *live) add(it *Item) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ids == nil || len(l.ids) > 20000 {
		l.ids, l.items = map[string]int64{}, map[int64]*Item{}
	}
	k := fmt.Sprintf("%d\n%s\n%d\n%d", it.Account, it.msg.Folder, it.msg.UIDValidity, it.msg.UID)
	if l.ids[k] == 0 {
		l.next++
		l.ids[k] = liveBase + l.next
	}
	it.ID = l.ids[k]
	l.items[it.ID] = it
}

func (l *live) get(id int64) *Item { l.mu.Lock(); defer l.mu.Unlock(); return l.items[id] }

// forget drops the mails of a removed account.
func (l *live) forget(acct int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, id := range l.ids {
		if it := l.items[id]; it != nil && it.Account == acct {
			delete(l.items, id)
			delete(l.ids, k)
		}
	}
}

func (l *live) flag(ids []int64, seen, on bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, id := range ids {
		if old := l.items[id]; old != nil {
			it := *old // others may read the old value
			if seen {
				it.Seen = on
			} else {
				it.Flagged = on
			}
			l.items[id] = &it
		}
	}
}

func (a *App) item(ix *index, id int64) *Item {
	if id > liveBase {
		return a.live.get(id)
	}
	return ix.byID[id]
}

func folderOf(it *Item) string {
	return cmp.Or(it.msg.Folder, mailbox.Inbox)
}

func (a *App) saveFolders(ac store.Account, s *mailbox.Session, spam, filed []string) error {
	roles, err := s.Roles()
	if err != nil {
		return err
	}
	list := []store.Folder{}
	for _, r := range roles {
		f := store.Folder{Name: r.Name, Role: r.Role, Local: slices.Contains(filed, r.Name)}
		if f.Role == "spam" {
			f.Role = ""
		}
		if f.Name == ac.Archive {
			f.Role = "archive"
		}
		for _, n := range spam {
			if n == f.Name {
				f.Role = "spam"
			}
		}
		list = append(list, f)
	}
	return a.st.SaveFolderList(ac.ID, list)
}

// Folder reads one page of any folder. Nothing is stored.
func (a *App) Folder(acct int64, name, query string, offset int) (*Page, error) {
	ix, err := a.indexed()
	if err != nil {
		return nil, err
	}
	ac, err := a.account(acct)
	if err != nil {
		return nil, err
	}
	role := ""
	for _, f := range ac.Folders {
		if f.Name == name {
			role = f.Role
		}
	}
	p := &Page{Items: []*Item{}}
	var msgs []*classify.Msg
	a.reader.mu.Lock()
	err = a.use(acct, func(s *mailbox.Session) (err error) {
		msgs, p.Total, err = s.Page(name, query, offset, pageOf)
		return
	})
	a.reader.mu.Unlock()
	if err != nil {
		return nil, err
	}
	for _, m := range msgs {
		p.Items = append(p.Items, a.liveItem(ix, ac, role, m))
	}
	return p, nil
}

func (a *App) liveItem(ix *index, ac store.Account, role string, m *classify.Msg) *Item {
	m.Kind, m.Account = ac.Kind, ac.ID
	it := &Item{Account: ac.ID, Group: Other, Name: m.FromName, Addr: m.FromAddr, Real: m.Hidden(), Subject: m.Subject, Date: m.Date, Seen: m.Seen, Flagged: m.Flagged, Mine: role == "sent", msg: m}
	if role == "sent" || role == "drafts" {
		it.Name = m.To
	} else {
		it.Warn = strings.Join(ix.known.Suspicious(m), ". ")
		if role == "spam" && it.Warn == "" {
			it.Warn = "This mail is in a spam folder"
		}
		if it.Warn == "" {
			it.Unsub = unsubOf(m, Other)
		}
	}
	a.live.add(it)
	return it
}

// ---- send ----

func guessSMTP(imap string) (host string, port int, security string) {
	switch imap {
	case "imap.gmx.net":
		return "mail.gmx.net", 465, "tls"
	case "imap.gmx.com":
		return "mail.gmx.com", 465, "tls"
	case "imap.mail.me.com":
		return "smtp.mail.me.com", 587, "starttls"
	case "imap.web.de":
		return "smtp.web.de", 587, "starttls"
	case "secureimap.t-online.de":
		return "securesmtp.t-online.de", 465, "tls"
	}
	if rest, ok := strings.CutPrefix(imap, "imap."); ok {
		return "smtp." + rest, 465, "tls"
	}
	return imap, 465, "tls" // many servers use one name for both
}

// sending fills the gaps for accounts from older versions.
func sending(ac store.Account) store.Account {
	if ac.SMTPHost == "" {
		ac.SMTPHost, ac.SMTPPort, ac.SMTPSecurity = guessSMTP(ac.Host)
	}
	if ac.FromAddr == "" && strings.Contains(ac.Username, "@") {
		ac.FromAddr = ac.Username
	}
	return ac
}

// RenameAccount changes only the name that the page shows.
func (a *App) RenameAccount(id int64, name string) error {
	defer a.begin()()
	if _, err := a.account(id); err != nil {
		return err
	}
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return errors.New("Enter a name")
	}
	if len([]rune(name)) > 30 {
		return errors.New("Use a name with at most 30 characters")
	}
	return a.st.RenameAccount(id, name)
}

func (a *App) SetSending(n store.Account) error {
	defer a.begin()()
	n.SMTPHost, n.FromAddr, n.FromName = strings.ToLower(strings.TrimSpace(n.SMTPHost)), strings.TrimSpace(n.FromAddr), strings.TrimSpace(n.FromName)
	if _, err := mail.ParseAddress(n.FromAddr); err != nil {
		return errors.New("Your address is not valid")
	}
	if n.SMTPHost == "" || strings.ContainsAny(n.SMTPHost, "/: \t") || n.SMTPPort < 1 || n.SMTPPort > 65535 || n.SMTPSecurity != "tls" && n.SMTPSecurity != "starttls" {
		return errors.New("The SMTP server is not valid")
	}
	return a.st.SetSending(n)
}

type Draft struct {
	Account int64          `json:"account"`
	To      string         `json:"to"`
	Cc      string         `json:"cc"`
	Bcc     string         `json:"bcc"`
	Subject string         `json:"subject"`
	Text    string         `json:"text"`
	ReplyTo int64          `json:"replyTo"` // the mail that this one answers
	Draft   int64          `json:"draft"`   // the saved draft that this one replaces
	Keep    []int          `json:"keep"`    // the files of Draft that stay
	Forward int64          `json:"forward"` // the mail that gives the files of Take
	Take    []int          `json:"take"`
	Files   []mailbox.File `json:"-"`
}

type Sent struct {
	Note  string `json:"note"`            // set if the mail left, but no copy was saved
	Draft int64  `json:"draft,omitempty"` // the saved draft. 0: the server does not tell it
}

// maxFiles keeps a mail with files below the limit of most servers.
const maxFiles = 20 << 20

// compose makes the mail. It returns the old draft that this mail replaces, if any.
func keepFiles(m *mailbox.Mail, b *mailbox.Body, keep []int) error {
	for _, i := range keep {
		if b.Cut || i < 0 || i >= len(b.Files) {
			return errors.New("A file of the old mail is missing")
		}
		m.Files = append(m.Files, b.Files[i])
	}
	return nil
}

func (a *App) compose(d Draft, draft bool) (ac store.Account, m *mailbox.Mail, old *Item, err error) {
	if ac, err = a.account(d.Account); err != nil {
		return
	}
	ac = sending(ac)
	m = &mailbox.Mail{From: &mail.Address{Name: ac.FromName, Address: ac.FromAddr}, Subject: d.Subject, Text: d.Text}
	if ac.FromAddr == "" {
		return ac, nil, nil, errors.New("Set your address in Accounts first")
	}
	for _, f := range []struct {
		in  string
		out *[]*mail.Address
	}{{d.To, &m.To}, {d.Cc, &m.Cc}, {d.Bcc, &m.Bcc}} {
		in := strings.Trim(strings.ReplaceAll(f.in, ";", ","), " ,")
		if in == "" {
			continue
		}
		if *f.out, err = mail.ParseAddressList(in); err != nil {
			return ac, nil, nil, fmt.Errorf("This address is not valid: %s", in)
		}
	}
	if len(m.To) == 0 && !draft {
		return ac, nil, nil, errors.New("Add an address")
	}
	if d.Draft != 0 {
		it, b, err := a.Read(d.Draft)
		if err != nil {
			return ac, nil, nil, err
		}
		if it.Account != ac.ID || folderOf(it) != roleFolder(ac, "drafts") {
			return ac, nil, nil, errors.New("This mail is not a draft")
		}
		old, m.InReplyTo, m.References = it, b.InReplyTo, b.References
		if err = keepFiles(m, b, d.Keep); err != nil {
			return ac, nil, nil, err
		}
	}
	if len(d.Take) > 0 {
		_, b, err := a.Read(d.Forward)
		if err != nil {
			return ac, nil, nil, err
		}
		if err = keepFiles(m, b, d.Take); err != nil {
			return ac, nil, nil, err
		}
	}
	m.Files = append(m.Files, d.Files...)
	size := 0
	for _, f := range m.Files {
		size += len(f.Data)
	}
	if size > maxFiles {
		return ac, nil, nil, errors.New("The files are too big. The limit is 20 MB")
	}
	if d.ReplyTo != 0 {
		// If the first mail is gone, the reply still goes out, without a thread.
		if _, b, err := a.Read(d.ReplyTo); err == nil {
			m.InReplyTo, m.References = b.MessageID, b.References
		}
	}
	return ac, m, old, nil
}

func roleFolder(ac store.Account, role string) string {
	for _, f := range ac.Folders {
		if f.Role == role {
			return f.Name
		}
	}
	return ""
}

func (a *App) Send(d Draft) (*Sent, error) {
	ac, m, old, err := a.compose(d, false)
	if err != nil {
		return nil, err
	}
	return a.deliver(ac, m, old)
}

func (a *App) deliver(ac store.Account, m *mailbox.Mail, old *Item) (*Sent, error) {
	res, err := a.send(ac, m)
	if err == nil {
		var to []Contact
		for _, p := range slices.Concat(m.To, m.Cc, m.Bcc) {
			to = append(to, Contact{p.Name, p.Address})
		}
		a.remember(to)
	}
	if err == nil && old != nil && a.drop(old) != nil && res.Note == "" {
		res.Note = "Sent, but the draft is still there"
	}
	return res, err
}

// SaveDraft stores the mail in the drafts folder of the server. The old copy goes to the trash.
func (a *App) SaveDraft(d Draft) (*Sent, error) {
	ac, m, old, err := a.compose(d, true)
	if err != nil {
		return nil, err
	}
	folder := roleFolder(ac, "drafts")
	if folder == "" {
		return nil, errors.New("This account has no drafts folder")
	}
	raw, err := m.Build(true)
	if err != nil {
		return nil, err
	}
	a.reader.mu.Lock()
	var saveErr error
	var valid, uid uint32
	err = a.use(ac.ID, func(s *mailbox.Session) error {
		if err := s.Ping(); err != nil {
			return err // a new connection, and then one more try
		}
		if valid, uid, saveErr = s.Save(folder, raw, true); saveErr == nil && uid == 0 {
			valid, uid, _ = s.Locate(folder, m.ID)
		}
		return nil
	})
	a.reader.mu.Unlock()
	if err = cmp.Or(err, saveErr); err != nil {
		return nil, fmt.Errorf("Draft not saved: %w", err)
	}
	res := &Sent{}
	if uid != 0 {
		it := &Item{Account: ac.ID, Group: Other, Subject: m.Subject, Date: time.Now().Unix(), Seen: true, msg: &classify.Msg{Account: ac.ID, Folder: folder, UIDValidity: valid, UID: uid}}
		a.live.add(it)
		res.Draft = it.ID
	}
	if old != nil && a.drop(old) != nil {
		res.Note = "Saved, but the old draft is still there"
	}
	return res, nil
}

// DropDraft moves a draft to the trash.
func (a *App) DropDraft(id int64) error {
	it, _, err := a.Read(id)
	if err != nil {
		return err
	}
	ac, err := a.account(it.Account)
	if err != nil {
		return err
	}
	if folderOf(it) != roleFolder(ac, "drafts") {
		return errors.New("This mail is not a draft")
	}
	return a.drop(it)
}

func (a *App) drop(it *Item) error {
	a.reader.mu.Lock()
	defer a.reader.mu.Unlock()
	return a.use(it.Account, func(s *mailbox.Session) error { return s.Drop(folderOf(it), it.msg.UIDValidity, it.msg.UID) })
}

func (a *App) smtp(ac store.Account, pw string) mailbox.Config {
	sec := ac.SMTPSecurity
	if a.insecure {
		sec = "insecure"
	}
	return mailbox.Config{Host: ac.SMTPHost, Port: ac.SMTPPort, Security: sec, Username: ac.Username, Password: pw}
}

func (a *App) send(ac store.Account, m *mailbox.Mail) (*Sent, error) {
	raw, err := m.Build(false)
	if err != nil {
		return nil, err
	}
	pw, err := a.secrets.Get(secretKey(ac))
	if err != nil {
		return nil, fmt.Errorf("cannot read the saved password: %w", err)
	}
	if err := mailbox.Send(a.smtp(ac, pw), m, raw); err != nil {
		return nil, fmt.Errorf("Not sent: %w", err)
	}
	// From here the mail is out. A failure must not look like "not sent".
	folder := roleFolder(ac, "sent")
	a.reader.mu.Lock()
	defer a.reader.mu.Unlock()
	saved := false
	var saveErr error
	err = a.use(ac.ID, func(s *mailbox.Session) error {
		if err := s.Ping(); err != nil && !saved {
			return err
		}
		if s.Gmail() {
			saved = true
		} else if folder != "" && !saved {
			_, _, saveErr = s.Save(folder, raw, false) // no second try: it could save two copies
			saved = saveErr == nil
		}
		return nil
	})
	if err != nil || !saved {
		return &Sent{Note: "Sent, but no copy in the sent folder"}, nil
	}
	return &Sent{}, nil
}

// ---- unsubscribe ----

// Unsub tells how to leave a sender.
type Unsub struct {
	Method string `json:"method"` // post (one click), mail, or link (opens in the browser)
	Host   string `json:"host"`
	URL    string `json:"url"` // for link only
	Risky  bool   `json:"risky"`
	target string
}

// unsubOf reads the header. Senders that look fake never get a button.
func unsubOf(m *classify.Msg, group int) *Unsub {
	if group == Suspicious || m.DMARCFail {
		return nil
	}
	var web, mailto string
	for _, p := range strings.Split(m.Unsub, "<") {
		t, _, ok := strings.Cut(p, ">")
		if t = strings.TrimSpace(t); !ok {
			continue
		}
		if strings.HasPrefix(strings.ToLower(t), "mailto:") && mailto == "" {
			mailto = t
		} else if mailbox.WebLink(t) && (web == "" || strings.HasPrefix(web, "http:")) {
			web = t
		}
	}
	// A verified sender is a real company. All other spam only learns that you exist.
	u := &Unsub{Risky: group == Spam && !m.AuthPass}
	switch {
	case web != "" && m.UnsubPost && strings.HasPrefix(web, "https:"):
		u.Method, u.target = "post", web
	case mailto != "":
		u.Method, u.target = "mail", mailto
	case web != "":
		u.Method, u.target, u.URL = "link", web, web
	default:
		return nil
	}
	if p, err := url.Parse(u.target); err == nil {
		u.Host = p.Hostname()
		if u.Method == "mail" {
			u.Host = p.Opaque[strings.LastIndex(p.Opaque, "@")+1:]
		}
	}
	return u
}

// UnsubFor also uses a link from the text of an open mail.
func UnsubFor(it *Item, b *mailbox.Body) *Unsub {
	if it.Unsub != nil || b.Unsub == "" || it.Warn != "" || it.fake {
		return it.Unsub
	}
	m := *it.msg
	m.Unsub, m.UnsubPost = "<"+b.Unsub+">", false
	return unsubOf(&m, it.Group)
}

// findSpamLinks reads the newest spam mail of each sender that has no
// unsubscribe header, and looks for a link in the text.
func (a *App) findSpamLinks(ac store.Account, s *mailbox.Session) error {
	spam, err := a.st.Messages(store.Spam)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	n := 0
	for _, m := range spam { // newest first
		if m.Account != ac.ID || seen[m.FromAddr] {
			continue
		}
		seen[m.FromAddr] = true
		if m.Unsub != "" || m.DMARCFail || n >= 50 {
			continue
		}
		n++
		a.say("%s: looking for unsubscribe links in spam", ac.Name)
		b, err := s.Read(m.Folder, m.UIDValidity, m.UID)
		if errors.Is(err, mailbox.ErrGone) {
			continue
		}
		if err != nil {
			return err
		}
		link := "-"
		if b.Unsub != "" {
			link = "<" + b.Unsub + ">"
		}
		if err := a.st.SetUnsub(m.ID, link); err != nil {
			return err
		}
	}
	if n > 0 {
		a.rev.Add(1)
	}
	return nil
}

// Leave is one sender in the unsubscribe list.
type Leave struct {
	ID     int64           `json:"id"` // the mail that holds the link
	Kind   string          `json:"kind"`
	Name   string          `json:"name"`
	Sender string          `json:"sender"`
	Real   string          `json:"real,omitempty"`
	Inbox  map[int64]int   `json:"inbox"`
	Spam   map[int64]int   `json:"spam"`
	Unsub  *Unsub          `json:"unsub"`
	Mail   *Item           `json:"mail"`  // the last mail
	Mails  map[int64]*Item `json:"mails"` // the last mail of each account
	Still  bool            `json:"still"` // writes, although you left
	// IDs are the mails to archive or delete at once: no protected or starred mail.
	IDs map[int64][]int64 `json:"ids"`
}

// A sender has this time to stop. After that, it comes back to the list.
const leaveTime = 3 * 24 * 3600

// Unsubscribable lists the senders that you can leave and did not leave yet.
func (a *App) Unsubscribable() ([]*Leave, error) {
	ix, err := a.indexed()
	if err != nil {
		return nil, err
	}
	done, err := a.st.Unsubs()
	if err != nil {
		return nil, err
	}
	policy, err := a.st.Policy()
	if err != nil {
		return nil, err
	}
	by := map[string]*Leave{}
	out := []*Leave{}
	for _, it := range ix.items {
		k := it.msg.Kind + "\n" + it.Addr
		if it.Group == Suspicious {
			continue
		}
		l := by[k]
		if l == nil {
			l = &Leave{Kind: it.msg.Kind, Name: it.Name, Sender: it.Addr, Real: it.Real, Inbox: map[int64]int{}, Spam: map[int64]int{}, IDs: map[int64][]int64{}, Mails: map[int64]*Item{}}
			by[k] = l
			out = append(out, l)
		}
		if it.Unsub != nil && (l.Unsub == nil || l.Unsub.Risky && !it.Unsub.Risky) {
			l.Unsub, l.ID = it.Unsub, it.ID
		}
		if it.Group != Protected && !it.Flagged && policy.Locked(it.msg) == "" {
			l.IDs[it.Account] = append(l.IDs[it.Account], it.ID)
		}
		if l.Mail == nil || it.Date > l.Mail.Date {
			l.Mail = it
		}
		if last := l.Mails[it.Account]; last == nil || it.Date > last.Date {
			l.Mails[it.Account] = it
		}
		if it.Group == Spam {
			l.Spam[it.Account]++
		} else {
			l.Inbox[it.Account]++
		}
	}
	keep := out[:0]
	for _, l := range out {
		at, left := done[l.Kind+"\n"+l.Sender]
		l.Still = left && l.Mail.Date > at+leaveTime
		if l.Unsub != nil && (!left || l.Still) {
			keep = append(keep, l)
		}
	}
	size := func(l *Leave) (n int) {
		for _, c := range l.Inbox {
			n += c
		}
		for _, c := range l.Spam {
			n += c
		}
		return
	}
	sort.SliceStable(keep, func(i, j int) bool {
		if keep[i].Unsub.Risky != keep[j].Unsub.Risky {
			return !keep[i].Unsub.Risky
		}
		return size(keep[i]) > size(keep[j])
	})
	return keep, nil
}

// Unsubscribe leaves the sender of one mail. For a link, the browser opened it
// already, so this only remembers it. The target always comes from the mail.
func (a *App) Unsubscribe(id int64, risk bool) error {
	it, b, err := a.Read(id)
	if err != nil {
		return err
	}
	u := UnsubFor(it, b)
	if u == nil {
		return errors.New("This mail has no unsubscribe link")
	}
	if u.Risky && !risk {
		return errors.New("This sender is not verified")
	}
	switch u.Method {
	case "post":
		err = oneClick(u.target, a.insecure)
	case "mail":
		err = a.leaveByMail(it.Account, u.target)
	}
	if err != nil {
		return err
	}
	defer a.rev.Add(1)
	return a.st.AddUnsub(it.msg.Kind, it.Addr)
}

func (a *App) leaveByMail(acct int64, target string) error {
	u, err := url.Parse(target)
	if err != nil {
		return err
	}
	addr, err := url.PathUnescape(u.Opaque)
	if err != nil {
		return err
	}
	to, err := mail.ParseAddress(addr) // one address only
	if err != nil {
		return errors.New("The unsubscribe address is not valid")
	}
	ac, err := a.account(acct)
	if err != nil {
		return err
	}
	ac = sending(ac)
	if ac.FromAddr == "" {
		return errors.New("Set your address in Accounts first")
	}
	m := &mailbox.Mail{From: &mail.Address{Address: ac.FromAddr}, To: []*mail.Address{to}, Subject: "unsubscribe", Text: "unsubscribe", Plain: true}
	// mailto uses %20 for spaces, and a plus sign is a plus sign.
	q, _ := url.ParseQuery(strings.ReplaceAll(u.RawQuery, "+", "%2B"))
	for k, v := range q {
		switch strings.ToLower(k) {
		case "subject":
			m.Subject = v[0]
		case "body":
			m.Text = v[0]
		}
	}
	_, err = a.send(ac, m)
	return err
}

// oneClick sends the RFC 8058 request: no cookies, no redirects, and never to
// a private address, because the mail chooses the target.
func oneClick(target string, local bool) error {
	c := publicClient(local)
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(context.Background(), "POST", target, strings.NewReader("List-Unsubscribe=One-Click"))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	res, err := c.Do(req)
	if err != nil {
		return fmt.Errorf("Unsubscribe failed: %w", err)
	}
	res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("Unsubscribe failed: the server said %s", res.Status)
	}
	return nil
}

// publicClient refuses private addresses, also after a redirect.
func publicClient(local bool) *http.Client {
	d := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		ip := net.ParseIP(host)
		if err != nil || !local && !public(ip) {
			return errors.New("the address is not on the public internet")
		}
		return nil
	}}
	t := &http.Transport{DialContext: d.DialContext, TLSHandshakeTimeout: 10 * time.Second, DisableKeepAlives: true}
	return &http.Client{Timeout: 20 * time.Second, Transport: t}
}

func public(ip net.IP) bool {
	_, cgnat, _ := net.ParseCIDR("100.64.0.0/10")
	return ip != nil && ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !cgnat.Contains(ip)
}
