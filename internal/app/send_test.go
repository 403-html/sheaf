package app

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

func sendSetup(t *testing.T) (*env, *demo.SMTP) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	smtp, err := demo.StartSMTP()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(smtp.Close)
	acc, _ := e.st.Accounts()
	for _, ac := range acc {
		ac.SMTPHost, ac.SMTPPort, ac.SMTPSecurity, ac.FromName, ac.FromAddr = "127.0.0.1", smtp.Port, "tls", "Zoë", "me@example.com"
		if err := e.a.SetSending(ac); err != nil {
			t.Fatal(err)
		}
	}
	return e, smtp
}

func TestSendReply(t *testing.T) {
	e, smtp := sendSetup(t)
	e.send("work", "Anna <anna@y.example>", "Plan %d", 1)
	e.scan()
	p, _ := e.a.List(Filter{Limit: 1})
	d := Draft{Account: 1, To: "Anna <anna@y.example>; ben@y.example", Bcc: "hidden@y.example", Subject: "Re: Plan\r\nBcc: evil@y.example", Text: "Zażółć\n.\nend", ReplyTo: p.Items[0].ID}
	res, err := e.a.Send(d)
	if err != nil || res.Note != "" {
		t.Fatal(res, err)
	}
	got, rcpt := smtp.Got()
	head, body, _ := strings.Cut(got[0], "\r\n\r\n")
	if len(rcpt) != 3 || strings.Contains(got[0], "hidden@") || strings.Contains(head, "\r\nBcc:") || !strings.Contains(head, "In-Reply-To: <demo-1@example.com>") {
		t.Fatal(rcpt, got[0])
	}
	if !strings.HasSuffix(strings.TrimSpace(body), "\r\n.\r\nend") {
		t.Fatal(body)
	}
	e.count("work", "Sent", 1)

	d.To = "x@bad.example"
	if _, err := e.a.Send(d); err == nil {
		t.Fatal("the server refused this address")
	}
	d.To = "not an address"
	if _, err := e.a.Send(d); err == nil {
		t.Fatal("expected an error")
	}
	e.count("work", "Sent", 1)
	if got, _ := smtp.Got(); len(got) != 1 {
		t.Fatal(len(got))
	}
}

func TestOtherFolder(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	for _, m := range []demo.Mail{{From: "Anna <anna@y.example>", Subject: "One"}, {From: "Ben <ben@y.example>", Subject: "Two"}, {From: "PayPal <x@paypa1.com>", Subject: "Three"}} {
		m.Folder = "Trash"
		if err := e.srv.Deliver("work", m); err != nil {
			t.Fatal(err)
		}
	}
	e.scan()
	if acc, _ := e.st.Accounts(); len(acc[0].Folders) != 6 {
		t.Fatal(acc[0].Folders)
	}
	p, err := e.a.Folder(1, "Trash", "", 0)
	if err != nil || p.Total != 3 || p.Items[0].Subject != "Three" || p.Items[0].Warn == "" {
		t.Fatal(p, err)
	}
	if p, err := e.a.Folder(1, "Trash", "ben two", 0); err != nil || p.Total != 1 {
		t.Fatal(p, err)
	}
	id := p.Items[2].ID
	if _, b, err := e.a.Read(id); err != nil || b.Text == "" {
		t.Fatal(b, err)
	}
	if err := e.a.SetFlag([]int64{id}, true, true); err != nil {
		t.Fatal(err)
	}
	if p, _ := e.a.Folder(1, "Trash", "", 0); !p.Items[2].Seen || p.Items[2].ID != id {
		t.Fatal(p.Items[2])
	}
	if _, err := e.a.ArchiveMails([]int64{id}); err == nil {
		t.Fatal("undo works for the inbox only")
	}
	if r, err := e.a.ToInbox([]int64{id}); err != nil || r.Restored != 1 {
		t.Fatal(r, err)
	}
	e.count("work", "Trash", 2)
	e.count("work", "INBOX", 1)
}

func TestUnsubscribe(t *testing.T) {
	e, smtp := sendSetup(t)
	posts := 0
	web := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.Method == "POST" && string(b) == "List-Unsubscribe=One-Click" {
			posts++
		}
	}))
	defer web.Close()
	pass := "Authentication-Results: mx; dmarc=pass\r\n"
	for _, m := range []demo.Mail{
		{From: "a@shop.example", Subject: "x", Extra: pass + "List-Unsubscribe: <mailto:out@shop.example?subject=stop%20me>\r\n"},
		{From: "b@junk.example", Subject: "x", Body: "\r\nTo unsubscribe:\r\nhttps://junk.example/bye?id=1.\r\n"},
		{From: "PayPal <c@paypa1.com>", Subject: "x", Extra: "List-Unsubscribe: <https://paypa1.com/>\r\n"},
		{From: "d@plain.example", Subject: "x"},
	} {
		m.Folder = "Spam"
		if err := e.srv.Deliver("work", m); err != nil {
			t.Fatal(err)
		}
	}
	e.scan()
	l, err := e.a.Unsubscribable()
	if err != nil || len(l) != 2 {
		for _, x := range l {
			t.Log(x, x.Unsub)
		}
		t.Fatal(len(l), err)
	}
	if u := l[0].Unsub; u.Method != "mail" || u.Risky || l[0].Sender != "a@shop.example" {
		t.Fatal(l[0], u)
	}
	if u := l[1].Unsub; u.URL != "https://junk.example/bye?id=1" || !u.Risky {
		t.Fatal(u)
	}
	if err := e.a.Unsubscribe(l[1].ID, false); err == nil {
		t.Fatal("a risky sender needs a second yes")
	}
	if err := e.a.Unsubscribe(l[0].ID, false); err != nil {
		t.Fatal(err)
	}
	got, rcpt := smtp.Got()
	if len(got) != 1 || rcpt[0] != "<out@shop.example>" || !strings.Contains(got[0], "Subject: stop me") {
		t.Fatal(rcpt, got)
	}
	if l, _ := e.a.Unsubscribable(); len(l) != 1 {
		t.Fatal(len(l))
	}
	// A sender that still writes days later comes back, with the last mail.
	late := func(d time.Duration, subject string) {
		t.Helper()
		if err := e.srv.Deliver("work", demo.Mail{From: "a@shop.example", Subject: subject, At: time.Now().Add(d)}); err != nil {
			t.Fatal(err)
		}
		e.scan()
	}
	late(24*time.Hour, "Too early")
	if l, _ := e.a.Unsubscribable(); len(l) != 1 {
		t.Fatal(len(l))
	}
	late(96*time.Hour, "Still here")
	if l, _ := e.a.Unsubscribable(); len(l) != 2 || !l[0].Still || l[0].Mail.Subject != "Still here" || len(l[0].IDs[1]) != 3 {
		t.Fatal(len(l), l[0], l[0].Mail)
	}
	// The test certificate is not trusted, so the request must fail.
	if err := oneClick(web.URL, true); err == nil || posts != 0 {
		t.Fatal("an untrusted certificate must stop the request")
	}
	if err := oneClick(web.URL, false); err == nil || !strings.Contains(err.Error(), "public internet") {
		t.Fatal(err)
	}
}

func TestUnsubMethod(t *testing.T) {
	for _, c := range []struct {
		h      string
		post   bool
		group  int
		pass   bool
		method string
		risky  bool
	}{
		{"<mailto:a@b.c>, <https://b.c/x>", true, Patterned, false, "post", false},
		{"<mailto:a@b.c>, <https://b.c/x>", false, Patterned, false, "mail", false},
		{"<http://b.c/x>", true, Patterned, false, "link", false},
		{"<https://b.c/x>", true, Spam, false, "post", true},
		{"<https://b.c/x>", true, Spam, true, "post", false},
		{"<javascript:alert(1)>", true, Patterned, false, "", false},
		{"<https://b.c/x>", true, Suspicious, true, "", false},
	} {
		u := unsubOf(&classify.Msg{Unsub: c.h, UnsubPost: c.post, AuthPass: c.pass}, c.group)
		if u == nil && c.method != "" || u != nil && (u.Method != c.method || u.Risky != c.risky) {
			t.Errorf("%+v: %+v", c, u)
		}
	}
	for ip, want := range map[string]bool{"8.8.8.8": true, "127.0.0.1": false, "10.0.0.1": false, "169.254.169.254": false, "::1": false, "100.64.0.1": false, "::ffff:192.168.0.1": false} {
		if public(net.ParseIP(ip)) != want {
			t.Error(ip)
		}
	}
}

// A bad outgoing server must not block reading.
func TestAddAccountNote(t *testing.T) {
	e, smtp := sendSetup(t)
	if err := e.srv.AddUser("new"); err != nil {
		t.Fatal(err)
	}
	ac := store.Account{Kind: "work", Host: "localhost", Port: e.srv.Port, Security: "tls", Username: "new", FromAddr: "new@x.example", SMTPHost: "127.0.0.1", SMTPPort: smtp.Port, SMTPSecurity: "tls"}
	if note, err := e.a.AddAccount(ac, demo.Password); err != nil || note != "" {
		t.Fatal(note, err)
	}
	acc, _ := e.st.Accounts()
	if got := acc[2]; got.SMTPPort != smtp.Port || got.FromAddr != "new@x.example" {
		t.Fatal(got)
	}
	if err := e.a.RemoveAccount(acc[2].ID); err != nil {
		t.Fatal(err)
	}
	ac.SMTPPort = 1
	if note, err := e.a.AddAccount(ac, demo.Password); err != nil || note == "" {
		t.Fatal(note, err)
	}
}

func TestDelete(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.send("work", bot, "Report number %d is ready", 3)
	if err := e.srv.Deliver("work", demo.Mail{From: bot, Subject: "Report number 9 is ready", Flagged: true}); err != nil {
		t.Fatal(err)
	}
	e.scan()
	p, err := e.a.List(Filter{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, it := range p.Items {
		ids = append(ids, it.ID)
	}
	r, err := e.a.DeleteMails(ids)
	if err != nil || r.Deleted != 3 || r.Archived != 0 || r.Skipped != 1 {
		t.Fatal(r, err)
	}
	e.count("work", "INBOX", 1)
	e.count("work", "Trash", 3)
	s, _ := e.a.State()
	if b := s.Batches[0]; b.To != store.ToTrash || b.Automatic || b.Moved != 3 {
		t.Fatal(b)
	}
	if n, lost, err := e.a.Undo(s.Batches[0].ID); n != 3 || lost != 0 || err != nil {
		t.Fatal(n, lost, err)
	}
	e.count("work", "INBOX", 4)
	e.count("work", "Trash", 0)
}

// The settings can name a short user although the server wants the address.
func TestAddAccountFullAddress(t *testing.T) {
	e, smtp := sendSetup(t)
	if err := e.srv.AddUser("full@x.example"); err != nil {
		t.Fatal(err)
	}
	ac := store.Account{Kind: "work", Host: "localhost", Port: e.srv.Port, Security: "tls", Username: "full", FromAddr: "full@x.example", SMTPHost: "127.0.0.1", SMTPPort: smtp.Port, SMTPSecurity: "tls"}
	if _, err := e.a.AddAccount(ac, "wrong"); err == nil {
		t.Fatal("a wrong password must fail")
	}
	if _, err := e.a.AddAccount(ac, demo.Password); err != nil {
		t.Fatal(err)
	}
	if acc, _ := e.st.Accounts(); acc[2].Username != "full@x.example" {
		t.Fatal(acc[2])
	}
	if _, err := e.a.AddAccount(ac, demo.Password); err == nil {
		t.Fatal("the same account must not be added twice")
	}
}

func TestSortByHand(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	for _, s := range []string{"Big summer party", "New shoes are here today", "Your invoice is ready", "Hello"} {
		if err := e.srv.Deliver("work", demo.Mail{From: "Mia <mia@shop.example>", Subject: s}); err != nil {
			t.Fatal(err)
		}
	}
	e.scan()
	if _, r := e.row(People); r.Counts[1] != 4 {
		t.Fatal(r.Counts)
	}
	p, err := e.a.PreviewPattern("mia@shop.example", "", "**", 0)
	if err != nil || p.Count != 3 || p.Total != 4 {
		t.Fatal(p, err)
	}
	for _, bad := range []string{"", "** x", "? *"} {
		if _, err := e.a.MakePattern("mia@shop.example", bad, "archive", 0); err == nil {
			t.Fatal(bad)
		}
	}
	if r, err := e.a.MakePattern("mia@shop.example", "**", "archive", 0); err != nil || r.Archived != 3 {
		t.Fatal(r, err) // "invoice" is a signal word, so that mail stays
	}
	e.count("work", "INBOX", 1)
	// Move the sender through the groups.
	for _, c := range []struct {
		to    string
		group int
	}{{"Bank", Protected}, {"Suspicious", Suspicious}, {"People", People}, {"School", Protected}, {"Patterns", Single}} {
		if err := e.a.SetGroup("mia@shop.example", c.to); err != nil {
			t.Fatal(c, err)
		}
		e.row(c.group)
	}
	if e.a.SetGroup("mia@shop.example", "Nope") == nil || e.a.SetGroup("who@x.example", "People") == nil {
		t.Fatal("must fail")
	}
	// Spam, with undo.
	if err := e.a.SetGroup("mia@shop.example", "Suspicious"); err != nil {
		t.Fatal(err)
	}
	if r, err := e.a.MoveSuspicious(0, store.ToSpam); err != nil || r.Spam != 1 {
		t.Fatal(r, err)
	}
	e.count("work", "Spam", 1)
	s, _ := e.a.State()
	if n, _, err := e.a.Undo(s.Batches[0].ID); n != 1 || err != nil || s.Batches[0].To != store.ToSpam {
		t.Fatal(n, err)
	}
	e.count("work", "INBOX", 1)
}

// A suspicious sender goes to trash or spam, or to another group, but never to the archive.
func TestSuspiciousChoices(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.send("work", "PayPal <x@paypa1.com>", "Hello %d", 3)
	e.send("work", "GitHub <y@githud.com>", "Hi %d", 2)
	e.scan()
	s, r := e.row(Suspicious)
	for _, bad := range []string{"once", "always", "keep"} {
		if _, err := e.a.Decide(Request{s.Rev, r.Key, 0, bad}); err == nil {
			t.Fatal(bad)
		}
	}
	first := r.Counts[1]
	if res := e.decide(Suspicious, 0, "trash"); res.Deleted != first || res.Archived+res.Spam+res.Skipped != 0 {
		t.Fatal(res)
	}
	e.count("work", "Trash", first)
	e.count("work", "Archive", 0)
	s, _ = e.a.State()
	if n, miss, err := e.a.Undo(s.Batches[0].ID); n != first || miss != 0 || err != nil {
		t.Fatal(n, miss, err)
	}
	if res, err := e.a.MoveSuspicious(0, store.ToTrash); err != nil || res.Deleted != 5 {
		t.Fatal(res, err)
	}
	s, _ = e.a.State()
	if n, _, err := e.a.Undo(s.Batches[0].ID); n != 5 || err != nil {
		t.Fatal(n, err)
	}
	if err := e.a.SetGroup("x@paypa1.com", "People"); err != nil {
		t.Fatal(err)
	}
	if _, r := e.row(People); r.Counts[1] != 3 {
		t.Fatal(r.Counts)
	}
}

// A "delete always" rule takes only spam, at the click and at each scan.
func TestSweep(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	put := func(folder, from, subject string) {
		t.Helper()
		if err := e.srv.Deliver("work", demo.Mail{Folder: folder, From: from, Subject: subject}); err != nil {
			t.Fatal(err)
		}
	}
	put("Spam", "Lucky <a1@one.example>", "You won 100")
	put("Spam", "Lucky <b2@two.example>", "Your invoice is ready")
	put("Spam", "Lucky <anna@y.example>", "Photos")
	put("Spam", "Pills <c3@one.example>", "Cheap pills today")
	put("Spam", "Drugs <d4@three.example>", "Cheap pills today")
	put("INBOX", "Lucky <x@z.example>", "Lunch")
	put("INBOX", "Lucky <anna@y.example>", "Lunch on Friday")
	e.scan()
	see := func(field, sender, name, pat string, want int) {
		t.Helper()
		p, err := e.a.PreviewSweep(SweepDraft{Field: field, Sender: sender, Name: name, Pattern: pat})
		if err != nil || p.Count != want || p.Total != 5 {
			t.Fatal(field, p, err)
		}
	}
	see("sender", "a1@one.example", "", "**", 1)
	see("domain", "a1@one.example", "", "**", 2)
	see("name", "a1@one.example", "LUCKY", "**", 2) // Anna also writes to the inbox
	see("sender", "anna@y.example", "", "**", 1)    // but her address can be named
	see("any", "", "", "cheap pills today", 2)
	see("any", "", "", "**", 0)
	for _, bad := range []SweepDraft{{Field: "any", Pattern: "**"}, {Field: "name", Pattern: "**"}, {Field: "x", Sender: "a@b.c", Pattern: "**"}} {
		if _, err := e.a.MakeSweep(bad); err == nil {
			t.Fatal(bad)
		}
	}
	if r, err := e.a.MakeSweep(SweepDraft{Field: "name", Name: "Lucky", Pattern: "**"}); err != nil || r.Deleted != 2 || len(r.Errors) > 0 {
		t.Fatal(r, err)
	}
	e.count("work", "Trash", 2)
	e.count("work", "Spam", 3)
	e.count("work", "INBOX", 2)
	s, _ := e.a.State()
	if n, miss, err := e.a.Undo(s.Batches[0].ID); n != 2 || miss != 0 || err != nil {
		t.Fatal(n, miss, err)
	}
	e.count("work", "Spam", 5)
	// The next scan takes new spam, but not the mails that came back.
	put("Spam", "Lucky <e5@four.example>", "New prize")
	put("INBOX", "Lucky <f6@five.example>", "Real mail")
	if r := e.scan(); r.Deleted != 1 || r.Archived != 0 {
		t.Fatal(r)
	}
	e.count("work", "Spam", 5)
	e.count("work", "INBOX", 3)
	s, r := e.row(Spam)
	if res, err := e.a.Decide(Request{s.Rev, r.Key, 0, "trash"}); err != nil || res.Deleted == 0 {
		t.Fatal(res, err)
	}
	if err := e.a.DeleteSweep(s.Sweeps[0].ID); err != nil {
		t.Fatal(err)
	}
	put("Spam", "Lucky <g7@six.example>", "Again")
	if r := e.scan(); r.Deleted != 0 {
		t.Fatal(r)
	}
}

// The page shows the newest mails while the first scan still downloads.
func TestScanInParts(t *testing.T) {
	e := setup(t, imap.CapMove)
	e.send("work", "bot@build.example", "Build %d is ready", 3000)
	if err := e.srv.Deliver("work", demo.Mail{From: "bot@build.example", Subject: "The newest"}); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := e.a.Scan(); done <- err }()
	parts := map[int]bool{}
	for {
		select {
		case err := <-done:
			if err != nil || len(parts) == 0 {
				t.Fatal(parts, err)
			}
			if p, err := e.a.List(Filter{Limit: 1}); err != nil || p.Total != 3001 {
				t.Fatal(p, err)
			}
			return
		default:
		}
		p, err := e.a.List(Filter{Query: "build", Limit: 1})
		if err != nil {
			t.Fatal(err)
		}
		if p.Total > 0 && p.Total < 3001 {
			parts[p.Total] = true
			if q, err := e.a.List(Filter{Query: "newest", Limit: 1}); len(p.Keys) == 0 || p.Total%200 != 0 || err != nil || q.Total != 1 {
				t.Fatal(p.Total, q, err)
			}
		}
	}
}

// A draft keeps its files, its addresses and its thread, and leaves the folder when it is sent.
func TestDraft(t *testing.T) {
	e, smtp := sendSetup(t)
	e.scan()
	file := []byte(strings.Repeat("\x00\xffbinary\r\n.\r\n", 9000))
	d := Draft{Account: 1, Bcc: "Zoë <hidden@x.example>", Subject: "Zażółć", Text: "Half", Files: []mailbox.File{{Name: "Żółw 1.pdf", Data: file}, {Name: "note.eml", Data: []byte("x")}}}
	saved, err := e.a.SaveDraft(d)
	if err != nil || saved.Note != "" {
		t.Fatal(saved, err)
	}
	open := func() (*Item, *mailbox.Body) {
		t.Helper()
		e.count("work", "Drafts", 1)
		p, err := e.a.Folder(1, "Drafts", "", 0)
		if err != nil || len(p.Items) != 1 {
			t.Fatal(p, err)
		}
		it, b, err := e.a.Read(p.Items[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		return it, b
	}
	it, b := open()
	if saved.Draft != it.ID {
		t.Fatal("a save must name the new draft", saved.Draft, it.ID)
	}
	// Some servers do not tell the UID. Then the Message-ID finds the draft.
	e.a.reader.mu.Lock()
	err = e.a.use(1, func(s *mailbox.Session) error {
		valid, uid, err := s.Locate("Drafts", b.MessageID)
		if valid != it.msg.UIDValidity || uid != it.msg.UID || uid == 0 {
			t.Error("not found", valid, uid, it.msg.UID)
		}
		return err
	})
	e.a.reader.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if it.Subject != "Zażółć" || b.Text != "Half" || len(b.Files) != 2 || b.Files[0].Name != "Żółw 1.pdf" || !bytes.Equal(b.Files[0].Data, file) || b.Bcc[0] != "Zoë <hidden@x.example>" {
		t.Fatal(it, b.Text, b.Bcc, len(b.Files))
	}
	// The next copy keeps one file and adds one. The old copy goes to the trash.
	d = Draft{Account: 1, Draft: it.ID, Keep: []int{0}, To: "a@x.example", Bcc: "hidden@x.example", Subject: "Done", Text: "Full", Files: []mailbox.File{{Name: "b.txt", Data: []byte("b")}}}
	if _, err := e.a.SaveDraft(d); err != nil {
		t.Fatal(err)
	}
	e.count("work", "Trash", 1)
	it, b = open()
	if len(b.Files) != 2 || !bytes.Equal(b.Files[0].Data, file) || b.Files[1].Name != "b.txt" {
		t.Fatal(b.Files)
	}
	d.Draft, d.Keep, d.Files = it.ID, []int{0, 1}, nil
	for _, bad := range []Draft{{Account: 1, Draft: it.ID, Keep: []int{5}}, {Account: 2, Draft: it.ID}, {Account: 1, Files: []mailbox.File{{Data: make([]byte, maxFiles+1)}}}} {
		if _, err := e.a.SaveDraft(bad); err == nil {
			t.Fatal(bad.Draft, bad.Keep)
		}
	}
	if s, err := e.a.Send(d); err != nil || s.Note != "" {
		t.Fatal(s, err)
	}
	e.count("work", "Drafts", 0)
	e.count("work", "Trash", 2)
	e.count("work", "Sent", 1)
	got, rcpt := smtp.Got()
	if len(got) != 1 || len(rcpt) != 2 || strings.Contains(got[0], "hidden@x") {
		t.Fatal(rcpt, len(got))
	}
	if s := mailbox.ParseBody([]byte(got[0])); s.Text != "Full" || len(s.Files) != 2 || !bytes.Equal(s.Files[0].Data, file) {
		t.Fatal(s.Text, len(s.Files))
	}
	// A mail in another folder is not a draft.
	p, err := e.a.Folder(1, "Sent", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.a.DropDraft(p.Items[0].ID); err == nil {
		t.Fatal("only drafts")
	}
	e.count("work", "Sent", 1)
}

func TestReplyDraftKeepsThread(t *testing.T) {
	e, smtp := sendSetup(t)
	e.send("work", "Anna <anna@x.example>", "Lunch %d?", 1)
	e.scan()
	p, _ := e.a.List(Filter{Limit: 1})
	_, b, err := e.a.Read(p.Items[0].ID)
	if err != nil || b.MessageID == "" {
		t.Fatal(b, err)
	}
	if _, err := e.a.SaveDraft(Draft{Account: 1, ReplyTo: p.Items[0].ID, To: "anna@x.example", Subject: "Re: Lunch", Text: "Yes"}); err != nil {
		t.Fatal(err)
	}
	f, err := e.a.Folder(1, "Drafts", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.a.Send(Draft{Account: 1, Draft: f.Items[0].ID, To: "anna@x.example", Subject: "Re: Lunch", Text: "Yes!"}); err != nil {
		t.Fatal(err)
	}
	got, _ := smtp.Got()
	if s := mailbox.ParseBody([]byte(got[0])); s.InReplyTo != b.MessageID || s.References != "<"+b.MessageID+">" {
		t.Fatal(s.InReplyTo, s.References)
	}
}
