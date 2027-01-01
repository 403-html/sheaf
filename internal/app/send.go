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
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/emersion/go-message/mail"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

const (
	portIMAP       = 993
	portSMTPS      = 465
	portSubmission = 587
	maxName        = 30
	webTime        = 20 * time.Second // for an unsubscribe request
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

func (l *live) add(item *Item) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ids == nil || len(l.ids) > 20000 {
		l.ids, l.items = map[string]int64{}, map[int64]*Item{}
	}
	key := fmt.Sprintf("%d\n%s\n%d\n%d", item.Account, item.msg.Folder, item.msg.UIDValidity, item.msg.UID)
	if l.ids[key] == 0 {
		l.next++
		l.ids[key] = liveBase + l.next
	}
	item.ID = l.ids[key]
	l.items[item.ID] = item
}

func (l *live) get(id int64) *Item { l.mu.Lock(); defer l.mu.Unlock(); return l.items[id] }

// forget drops the mails of a removed account.
func (l *live) forget(acct int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key, id := range l.ids {
		if item := l.items[id]; item != nil && item.Account == acct {
			delete(l.items, id)
			delete(l.ids, key)
		}
	}
}

func (l *live) flag(ids []int64, seen, isOn bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, id := range ids {
		if old := l.items[id]; old != nil {
			item := *old // others may read the old value
			if seen {
				item.Seen = isOn
			} else {
				item.Flagged = isOn
			}
			l.items[id] = &item
		}
	}
}

func (a *App) item(all *index, id int64) *Item {
	if id > liveBase {
		return a.live.get(id)
	}
	return all.byID[id]
}

func folderOf(item *Item) string {
	return cmp.Or(item.msg.Folder, mailbox.Inbox)
}

func (a *App) saveFolders(account store.Account, session *mailbox.Session, spam, filed []string) error {
	roles, err := session.Roles()
	if err != nil {
		return err
	}
	list := []store.Folder{}
	for _, role := range roles {
		folder := store.Folder{Name: role.Name, Role: role.Role, Local: slices.Contains(filed, role.Name)}
		if folder.Role == mailbox.RoleSpam {
			folder.Role = ""
		}
		if folder.Name == account.Archive {
			folder.Role = mailbox.RoleArchive
		}
		for _, file := range spam {
			if file == folder.Name {
				folder.Role = mailbox.RoleSpam
			}
		}
		list = append(list, folder)
	}
	return a.st.SaveFolderList(account.ID, list)
}

// Folder reads one page of any folder. Nothing is stored.
func (a *App) Folder(acct int64, name, query string, offset int) (*Page, error) {
	index, err := a.indexed()
	if err != nil {
		return nil, err
	}
	account, err := a.account(acct)
	if err != nil {
		return nil, err
	}
	role := ""
	for _, folder := range account.Folders {
		if folder.Name == name {
			role = folder.Role
		}
	}
	found := &Page{Items: []*Item{}}
	var msgs []*classify.Msg
	a.reader.mu.Lock()
	err = a.use(acct, func(session *mailbox.Session) (err error) {
		msgs, found.Total, err = session.Page(name, query, offset, pageOf)
		return
	})
	a.reader.mu.Unlock()
	if err != nil {
		return nil, err
	}
	for _, msg := range msgs {
		found.Items = append(found.Items, a.liveItem(index, account, role, msg))
	}
	return found, nil
}

func (a *App) liveItem(all *index, account store.Account, role string, msg *classify.Msg) *Item {
	msg.Kind, msg.Account = account.Kind, account.ID
	item := &Item{Account: account.ID, Group: Other, Name: msg.FromName, Addr: msg.FromAddr, Real: msg.Hidden(), Subject: msg.Subject, Date: msg.Date, Seen: msg.Seen, Flagged: msg.Flagged, Mine: role == mailbox.RoleSent, msg: msg}
	if role == mailbox.RoleSent || role == mailbox.RoleDrafts {
		item.Name = msg.To
	} else {
		item.Warn = strings.Join(all.known.Suspicious(msg), ". ")
		if role == mailbox.RoleSpam && item.Warn == "" {
			item.Warn = "This mail is in a spam folder"
		}
		if item.Warn == "" {
			item.Unsub = unsubOf(msg, Other)
		}
	}
	a.live.add(item)
	return item
}

// ---- send ----

func guessSMTP(imap string) (host string, port int, security string) {
	switch imap {
	case "imap.gmx.net":
		return "mail.gmx.net", portSMTPS, mailbox.TLS
	case "imap.gmx.com":
		return "mail.gmx.com", portSMTPS, mailbox.TLS
	case "imap.mail.me.com":
		return "smtp.mail.me.com", portSubmission, mailbox.StartTLS
	case "imap.web.de":
		return "smtp.web.de", portSubmission, mailbox.StartTLS
	case "secureimap.t-online.de":
		return "securesmtp.t-online.de", portSMTPS, mailbox.TLS
	}
	if rest, ok := strings.CutPrefix(imap, "imap."); ok {
		return "smtp." + rest, portSMTPS, mailbox.TLS
	}
	return imap, portSMTPS, mailbox.TLS // many servers use one name for both
}

// sending fills the gaps for accounts from older versions.
func sending(account store.Account) store.Account {
	if account.SMTPHost == "" {
		account.SMTPHost, account.SMTPPort, account.SMTPSecurity = guessSMTP(account.Host)
	}
	if account.FromAddr == "" && strings.Contains(account.Username, "@") {
		account.FromAddr = account.Username
	}
	return account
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
	if len([]rune(name)) > maxName {
		return errors.New("Use a name with at most 30 characters")
	}
	return a.st.RenameAccount(id, name)
}

func (a *App) SetSending(account store.Account) error {
	defer a.begin()()
	account.SMTPHost, account.FromAddr, account.FromName = strings.ToLower(strings.TrimSpace(account.SMTPHost)), strings.TrimSpace(account.FromAddr), strings.TrimSpace(account.FromName)
	if _, err := mail.ParseAddress(account.FromAddr); err != nil {
		return errors.New("Your address is not valid")
	}
	if account.SMTPHost == "" || strings.ContainsAny(account.SMTPHost, "/: \t") || account.SMTPPort < 1 || account.SMTPPort > 65535 || account.SMTPSecurity != mailbox.TLS && account.SMTPSecurity != mailbox.StartTLS {
		return errors.New("The SMTP server is not valid")
	}
	return a.st.SetSending(account)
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
func keepFiles(mail *mailbox.Mail, body *mailbox.Body, keep []int) error {
	for _, i := range keep {
		if body.Cut || i < 0 || i >= len(body.Files) {
			return errors.New("A file of the old mail is missing")
		}
		mail.Files = append(mail.Files, body.Files[i])
	}
	return nil
}

// compose builds the mail. For a saved draft, it also returns the old one, which the new one replaces.
func (a *App) compose(source Draft, draft bool) (account store.Account, built *mailbox.Mail, old *Item, err error) {
	if account, err = a.account(source.Account); err != nil {
		return account, nil, nil, err
	}
	account = sending(account)
	built = &mailbox.Mail{From: &mail.Address{Name: account.FromName, Address: account.FromAddr}, Subject: source.Subject, Text: source.Text}
	if account.FromAddr == "" {
		return account, nil, nil, errors.New("Set your address in Accounts first")
	}
	if err = address(built, source); err != nil {
		return account, nil, nil, err
	}
	if len(built.To) == 0 && !draft {
		return account, nil, nil, errors.New("Add an address")
	}
	if source.Draft != 0 {
		if old, err = a.continueDraft(built, source, account); err != nil {
			return account, nil, nil, err
		}
	}
	if err = a.attach(built, source); err != nil {
		return account, nil, nil, err
	}
	if source.ReplyTo != 0 {
		// If the first mail is gone, the reply still goes out, without a thread.
		if _, body, err := a.Read(source.ReplyTo); err == nil {
			built.InReplyTo, built.References = body.MessageID, body.References
		}
	}
	return account, built, old, nil
}

// address reads the three address fields. Commas and semicolons both work.
func address(built *mailbox.Mail, source Draft) (err error) {
	for _, field := range []struct {
		in  string
		out *[]*mail.Address
	}{{source.To, &built.To}, {source.Cc, &built.Cc}, {source.Bcc, &built.Bcc}} {
		input := strings.Trim(strings.ReplaceAll(field.in, ";", ","), " ,")
		if input == "" {
			continue
		}
		if *field.out, err = mail.ParseAddressList(input); err != nil {
			return fmt.Errorf("This address is not valid: %s", input)
		}
	}
	return nil
}

// continueDraft takes the thread and the files of a saved draft.
func (a *App) continueDraft(built *mailbox.Mail, source Draft, account store.Account) (*Item, error) {
	item, body, err := a.Read(source.Draft)
	if err != nil {
		return nil, err
	}
	if item.Account != account.ID || folderOf(item) != roleFolder(account, mailbox.RoleDrafts) {
		return nil, errors.New("This mail is not a draft")
	}
	built.InReplyTo, built.References = body.InReplyTo, body.References
	return item, keepFiles(built, body, source.Keep)
}

// attach adds the files of a forwarded mail, and the new ones.
func (a *App) attach(built *mailbox.Mail, source Draft) error {
	if len(source.Take) > 0 {
		_, body, err := a.Read(source.Forward)
		if err != nil {
			return err
		}
		if err = keepFiles(built, body, source.Take); err != nil {
			return err
		}
	}
	built.Files = append(built.Files, source.Files...)
	size := 0
	for _, file := range built.Files {
		size += len(file.Data)
	}
	if size > maxFiles {
		return errors.New("The files are too big. The limit is 20 MB")
	}
	return nil
}

func roleFolder(account store.Account, role string) string {
	for _, folder := range account.Folders {
		if folder.Role == role {
			return folder.Name
		}
	}
	return ""
}

func (a *App) Send(draft Draft) (*Sent, error) {
	account, mail, old, err := a.compose(draft, false)
	if err != nil {
		return nil, err
	}
	return a.deliver(account, mail, old)
}

func (a *App) deliver(account store.Account, mail *mailbox.Mail, old *Item) (*Sent, error) {
	res, err := a.send(account, mail)
	if err == nil {
		var to []Contact
		for _, address := range slices.Concat(mail.To, mail.Cc, mail.Bcc) {
			to = append(to, Contact{address.Name, address.Address})
		}
		a.remember(to)
	}
	if err == nil && old != nil && a.drop(old) != nil && res.Note == "" {
		res.Note = "Sent, but the draft is still there"
	}
	return res, err
}

// SaveDraft stores the mail in the drafts folder of the server. The old copy goes to the trash.
func (a *App) SaveDraft(draft Draft) (*Sent, error) {
	account, mail, old, err := a.compose(draft, true)
	if err != nil {
		return nil, err
	}
	folder := roleFolder(account, mailbox.RoleDrafts)
	if folder == "" {
		return nil, errors.New("This account has no drafts folder")
	}
	raw, err := mail.Build(true)
	if err != nil {
		return nil, err
	}
	a.reader.mu.Lock()
	var saveErr error
	var valid, uid uint32
	err = a.use(account.ID, func(session *mailbox.Session) error {
		if err := session.Ping(); err != nil {
			return err // a new connection, and then one more try
		}
		if valid, uid, saveErr = session.Save(folder, raw, true); saveErr == nil && uid == 0 {
			valid, uid, _ = session.Locate(folder, mail.ID)
		}
		return nil
	})
	a.reader.mu.Unlock()
	if err = cmp.Or(err, saveErr); err != nil {
		return nil, fmt.Errorf("Draft not saved: %w", err)
	}
	res := &Sent{}
	if uid != 0 {
		item := &Item{Account: account.ID, Group: Other, Subject: mail.Subject, Date: time.Now().Unix(), Seen: true, msg: &classify.Msg{Account: account.ID, Folder: folder, UIDValidity: valid, UID: uid}}
		a.live.add(item)
		res.Draft = item.ID
	}
	if old != nil && a.drop(old) != nil {
		res.Note = "Saved, but the old draft is still there"
	}
	return res, nil
}

// DropDraft moves a draft to the trash.
func (a *App) DropDraft(id int64) error {
	item, _, err := a.Read(id)
	if err != nil {
		return err
	}
	account, err := a.account(item.Account)
	if err != nil {
		return err
	}
	if folderOf(item) != roleFolder(account, mailbox.RoleDrafts) {
		return errors.New("This mail is not a draft")
	}
	return a.drop(item)
}

func (a *App) drop(item *Item) error {
	a.reader.mu.Lock()
	defer a.reader.mu.Unlock()
	return a.use(item.Account, func(session *mailbox.Session) error {
		return session.Drop(folderOf(item), item.msg.UIDValidity, item.msg.UID)
	})
}

func (a *App) smtp(account store.Account, password string) mailbox.Config {
	sec := account.SMTPSecurity
	if a.insecure {
		sec = "insecure"
	}
	return mailbox.Config{Host: account.SMTPHost, Port: account.SMTPPort, Security: sec, Username: account.Username, Password: password}
}

func (a *App) send(account store.Account, mail *mailbox.Mail) (*Sent, error) {
	raw, err := mail.Build(false)
	if err != nil {
		return nil, err
	}
	password, err := a.secrets.Get(secretKey(account))
	if err != nil {
		return nil, fmt.Errorf("cannot read the saved password: %w", err)
	}
	if err := mailbox.Send(a.smtp(account, password), mail, raw); err != nil {
		return nil, fmt.Errorf("Not sent: %w", err)
	}
	// From here the mail is out. A failure must not look like "not sent".
	folder := roleFolder(account, mailbox.RoleSent)
	a.reader.mu.Lock()
	defer a.reader.mu.Unlock()
	saved := false
	var saveErr error
	err = a.use(account.ID, func(session *mailbox.Session) error {
		if err := session.Ping(); err != nil && !saved {
			return err
		}
		if session.Gmail() {
			saved = true
		} else if folder != "" && !saved {
			_, _, saveErr = session.Save(folder, raw, false) // no second try: it could save two copies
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
func unsubOf(msg *classify.Msg, group int) *Unsub {
	if group == Suspicious || msg.DMARCFail {
		return nil
	}
	web, mailto := unsubTargets(msg.Unsub)
	// A verified sender is a real company. All other spam only learns that you exist.
	unsub := &Unsub{Risky: group == Spam && !msg.AuthPass}
	switch {
	case web != "" && msg.UnsubPost && strings.HasPrefix(web, "https:"):
		unsub.Method, unsub.target = "post", web
	case mailto != "":
		unsub.Method, unsub.target = "mail", mailto
	case web != "":
		unsub.Method, unsub.target, unsub.URL = "link", web, web
	default:
		return nil
	}
	if link, err := url.Parse(unsub.target); err == nil {
		unsub.Host = link.Hostname()
		if unsub.Method == "mail" {
			unsub.Host = link.Opaque[strings.LastIndex(link.Opaque, "@")+1:]
		}
	}
	return unsub
}

// unsubTargets finds the best web link and the first address. A secure link wins.
func unsubTargets(header string) (web, mailto string) {
	for _, entry := range strings.Split(header, "<") {
		target, _, isClosed := strings.Cut(entry, ">")
		target = strings.TrimSpace(target)
		switch {
		case !isClosed:
		case strings.HasPrefix(strings.ToLower(target), "mailto:") && mailto == "":
			mailto = target
		case mailbox.WebLink(target) && (web == "" || strings.HasPrefix(web, "http:")):
			web = target
		}
	}
	return web, mailto
}

// UnsubFor also uses a link from the text of an open mail.
func UnsubFor(item *Item, body *mailbox.Body) *Unsub {
	if item.Unsub != nil || body.Unsub == "" || item.Warn != "" || item.fake {
		return item.Unsub
	}
	msg := *item.msg
	msg.Unsub, msg.UnsubPost = "<"+body.Unsub+">", false
	return unsubOf(&msg, item.Group)
}

// findSpamLinks reads the newest spam mail of each sender that has no
// unsubscribe header, and looks for a link in the text.
func (a *App) findSpamLinks(account store.Account, session *mailbox.Session) error {
	spam, err := a.st.Messages(store.Spam)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	total := 0
	for _, msg := range spam { // newest first
		if msg.Account != account.ID || seen[msg.FromAddr] {
			continue
		}
		seen[msg.FromAddr] = true
		if msg.Unsub != "" || msg.DMARCFail || total >= 50 {
			continue
		}
		total++
		a.say("%s: looking for unsubscribe links in spam", account.Name)
		body, err := session.Read(msg.Folder, msg.UIDValidity, msg.UID)
		if errors.Is(err, mailbox.ErrGone) {
			continue
		}
		if err != nil {
			return err
		}
		link := "-"
		if body.Unsub != "" {
			link = "<" + body.Unsub + ">"
		}
		if err := a.st.SetUnsub(msg.ID, link); err != nil {
			return err
		}
	}
	if total > 0 {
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
	index, err := a.indexed()
	if err != nil {
		return nil, err
	}
	done, doneErr := a.st.Unsubs()
	policy, policyErr := a.st.Policy()
	if err := errors.Join(doneErr, policyErr); err != nil {
		return nil, err
	}
	bySender := map[string]*Leave{}
	out := []*Leave{}
	for _, item := range index.items {
		if item.Group == Suspicious {
			continue
		}
		key := item.msg.Kind + "\n" + item.Addr
		if bySender[key] == nil {
			bySender[key] = &Leave{Kind: item.msg.Kind, Name: item.Name, Sender: item.Addr, Real: item.Real, Inbox: map[int64]int{}, Spam: map[int64]int{}, IDs: map[int64][]int64{}, Mails: map[int64]*Item{}}
			out = append(out, bySender[key])
		}
		bySender[key].add(item, policy)
	}
	out = slices.DeleteFunc(out, func(leave *Leave) bool {
		leftAt, left := done[leave.Kind+"\n"+leave.Sender]
		leave.Still = left && leave.Mail.Date > leftAt+leaveTime
		return leave.Unsub == nil || left && !leave.Still
	})
	slices.SortStableFunc(out, func(first, second *Leave) int {
		if first.Unsub.Risky != second.Unsub.Risky {
			if second.Unsub.Risky {
				return -1
			}
			return 1
		}
		return cmp.Compare(second.size(), first.size())
	})
	return out, nil
}

func (l *Leave) add(item *Item, policy classify.Policy) {
	if item.Unsub != nil && (l.Unsub == nil || l.Unsub.Risky && !item.Unsub.Risky) {
		l.Unsub, l.ID = item.Unsub, item.ID
	}
	if item.Group != Protected && !item.Flagged && policy.Locked(item.msg) == "" {
		l.IDs[item.Account] = append(l.IDs[item.Account], item.ID)
	}
	if l.Mail == nil || item.Date > l.Mail.Date {
		l.Mail = item
	}
	if last := l.Mails[item.Account]; last == nil || item.Date > last.Date {
		l.Mails[item.Account] = item
	}
	if item.Group == Spam {
		l.Spam[item.Account]++
	} else {
		l.Inbox[item.Account]++
	}
}

func (l *Leave) size() (total int) {
	for _, number := range l.Inbox {
		total += number
	}
	for _, number := range l.Spam {
		total += number
	}
	return total
}

// Unsubscribe leaves the sender of one mail. For a link, the browser opened it
// already, so this only remembers it. The target always comes from the mail.
func (a *App) Unsubscribe(id int64, risk bool) error {
	item, body, err := a.Read(id)
	if err != nil {
		return err
	}
	unsub := UnsubFor(item, body)
	if unsub == nil {
		return errors.New("This mail has no unsubscribe link")
	}
	if unsub.Risky && !risk {
		return errors.New("This sender is not verified")
	}
	switch unsub.Method {
	case "post":
		err = oneClick(unsub.target, a.insecure)
	case "mail":
		err = a.leaveByMail(item.Account, unsub.target)
	}
	if err != nil {
		return err
	}
	defer a.rev.Add(1)
	return a.st.AddUnsub(item.msg.Kind, item.Addr)
}

func (a *App) leaveByMail(acct int64, target string) error {
	link, err := url.Parse(target)
	if err != nil {
		return err
	}
	addr, err := url.PathUnescape(link.Opaque)
	if err != nil {
		return err
	}
	to, err := mail.ParseAddress(addr) // one address only
	if err != nil {
		return errors.New("The unsubscribe address is not valid")
	}
	account, err := a.account(acct)
	if err != nil {
		return err
	}
	account = sending(account)
	if account.FromAddr == "" {
		return errors.New("Set your address in Accounts first")
	}
	message := &mailbox.Mail{From: &mail.Address{Address: account.FromAddr}, To: []*mail.Address{to}, Subject: "unsubscribe", Text: "unsubscribe", Plain: true}
	// mailto uses %20 for spaces, and a plus sign is a plus sign.
	values, _ := url.ParseQuery(strings.ReplaceAll(link.RawQuery, "+", "%2B"))
	for key, list := range values {
		switch strings.ToLower(key) {
		case "subject":
			message.Subject = list[0]
		case "body":
			message.Text = list[0]
		}
	}
	_, err = a.send(account, message)
	return err
}

// oneClick sends the RFC 8058 request: no cookies, no redirects, and never to
// a private address, because the mail chooses the target.
func oneClick(target string, local bool) error {
	client := publicClient(local)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(context.Background(), "POST", target, strings.NewReader("List-Unsubscribe=One-Click"))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Unsubscribe failed: %w", err)
	}
	res.Body.Close()
	if res.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("Unsubscribe failed: the server said %s", res.Status)
	}
	return nil
}

// publicClient refuses private addresses, also after a redirect.
func publicClient(local bool) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		target := net.ParseIP(host)
		if err != nil || !local && !public(target) {
			return errors.New("the address is not on the public internet")
		}
		return nil
	}}
	transport := &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 10 * time.Second, DisableKeepAlives: true}
	return &http.Client{Timeout: webTime, Transport: transport}
}

func public(address net.IP) bool {
	_, cgnat, _ := net.ParseCIDR("100.64.0.0/10")
	return address != nil && address.IsGlobalUnicast() && !address.IsPrivate() && !address.IsLoopback() && !address.IsLinkLocalUnicast() && !cgnat.Contains(address)
}
