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
	oneEnv := setup(t, imap.CapMove, imap.CapUIDPlus)
	smtp, err := demo.StartSMTP()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(smtp.Close)
	acc, _ := oneEnv.st.Accounts()
	for _, account := range acc {
		account.SMTPHost, account.SMTPPort, account.SMTPSecurity, account.FromName, account.FromAddr = "127.0.0.1", smtp.Port, "tls", "Zoë", "me@example.com"
		if err := oneEnv.a.SetSending(account); err != nil {
			t.Fatal(err)
		}
	}
	return oneEnv, smtp
}

func TestSendReply(t *testing.T) {
	env, smtp := sendSetup(t)
	env.send("work", "Anna <anna@y.example>", "Plan %d", 1)
	env.scan()
	found, _ := env.a.List(Filter{Limit: 1})
	draft := Draft{Account: 1, To: "Anna <anna@y.example>; ben@y.example", Bcc: "hidden@y.example", Subject: "Re: Plan\r\nBcc: evil@y.example", Text: "Zażółć\n.\nend", ReplyTo: found.Items[0].ID}
	res, err := env.a.Send(draft)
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
	env.count("work", "Sent", 1)

	draft.To = "x@bad.example"
	if _, err := env.a.Send(draft); err == nil {
		t.Fatal("the server refused this address")
	}
	draft.To = "not an address"
	if _, err := env.a.Send(draft); err == nil {
		t.Fatal("expected an error")
	}
	env.count("work", "Sent", 1)
	if got, _ := smtp.Got(); len(got) != 1 {
		t.Fatal(len(got))
	}
}

func TestOtherFolder(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	for _, mail := range []demo.Mail{{From: "Anna <anna@y.example>", Subject: "One"}, {From: "Ben <ben@y.example>", Subject: "Two"}, {From: "PayPal <x@paypa1.com>", Subject: "Three"}} {
		mail.Folder = "Trash"
		if err := env.srv.Deliver("work", mail); err != nil {
			t.Fatal(err)
		}
	}
	env.scan()
	if acc, _ := env.st.Accounts(); len(acc[0].Folders) != 6 {
		t.Fatal(acc[0].Folders)
	}
	found, err := env.a.Folder(1, "Trash", "", 0)
	if err != nil || found.Total != 3 || found.Items[0].Subject != "Three" || found.Items[0].Warn == "" {
		t.Fatal(found, err)
	}
	if oneFound, err := env.a.Folder(1, "Trash", "ben two", 0); err != nil || oneFound.Total != 1 {
		t.Fatal(oneFound, err)
	}
	id := found.Items[2].ID
	if _, body, err := env.a.Read(id); err != nil || body.Text == "" {
		t.Fatal(body, err)
	}
	if err := env.a.SetFlag([]int64{id}, true, true); err != nil {
		t.Fatal(err)
	}
	if oneFound, _ := env.a.Folder(1, "Trash", "", 0); !oneFound.Items[2].Seen || oneFound.Items[2].ID != id {
		t.Fatal(oneFound.Items[2])
	}
	if _, err := env.a.ArchiveMails([]int64{id}); err == nil {
		t.Fatal("undo works for the inbox only")
	}
	if result, err := env.a.ToInbox([]int64{id}); err != nil || result.Restored != 1 {
		t.Fatal(result, err)
	}
	env.count("work", "Trash", 2)
	env.count("work", "INBOX", 1)
}

func TestUnsubscribe(t *testing.T) {
	env, smtp := sendSetup(t)
	posts := 0
	web := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		if r.Method == "POST" && string(data) == "List-Unsubscribe=One-Click" {
			posts++
		}
	}))
	defer web.Close()
	pass := "Authentication-Results: mx; dmarc=pass\r\n"
	for _, mail := range []demo.Mail{
		{From: "a@shop.example", Subject: "x", Extra: pass + "List-Unsubscribe: <mailto:out@shop.example?subject=stop%20me>\r\n"},
		{From: "b@junk.example", Subject: "x", Body: "\r\nTo unsubscribe:\r\nhttps://junk.example/bye?id=1.\r\n"},
		{From: "PayPal <c@paypa1.com>", Subject: "x", Extra: "List-Unsubscribe: <https://paypa1.com/>\r\n"},
		{From: "d@plain.example", Subject: "x"},
	} {
		mail.Folder = "Spam"
		if err := env.srv.Deliver("work", mail); err != nil {
			t.Fatal(err)
		}
	}
	env.scan()
	leaves, err := env.a.Unsubscribable()
	if err != nil || len(leaves) != 2 {
		for _, leave := range leaves {
			t.Log(leave, leave.Unsub)
		}
		t.Fatal(len(leaves), err)
	}
	if unsub := leaves[0].Unsub; unsub.Method != "mail" || unsub.Risky || leaves[0].Sender != "a@shop.example" {
		t.Fatal(leaves[0], unsub)
	}
	if unsub := leaves[1].Unsub; unsub.URL != "https://junk.example/bye?id=1" || !unsub.Risky {
		t.Fatal(unsub)
	}
	if err := env.a.Unsubscribe(leaves[1].ID, false); err == nil {
		t.Fatal("a risky sender needs a second yes")
	}
	if err := env.a.Unsubscribe(leaves[0].ID, false); err != nil {
		t.Fatal(err)
	}
	got, rcpt := smtp.Got()
	if len(got) != 1 || rcpt[0] != "<out@shop.example>" || !strings.Contains(got[0], "Subject: stop me") {
		t.Fatal(rcpt, got)
	}
	if oneLeaves, _ := env.a.Unsubscribable(); len(oneLeaves) != 1 {
		t.Fatal(len(oneLeaves))
	}
	// A sender that still writes days later comes back, with the last mail.
	late := func(wait time.Duration, subject string) {
		t.Helper()
		if err := env.srv.Deliver("work", demo.Mail{From: "a@shop.example", Subject: subject, At: time.Now().Add(wait)}); err != nil {
			t.Fatal(err)
		}
		env.scan()
	}
	late(24*time.Hour, "Too early")
	if oneLeaves, _ := env.a.Unsubscribable(); len(oneLeaves) != 1 {
		t.Fatal(len(oneLeaves))
	}
	late(96*time.Hour, "Still here")
	if oneLeaves, _ := env.a.Unsubscribable(); len(oneLeaves) != 2 || !oneLeaves[0].Still || oneLeaves[0].Mail.Subject != "Still here" || len(oneLeaves[0].IDs[1]) != 3 {
		t.Fatal(len(oneLeaves), oneLeaves[0], oneLeaves[0].Mail)
	}
}

func TestOneClick(t *testing.T) {
	posts := 0
	web := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { posts++ }))
	defer web.Close()
	// The test certificate is not trusted, so the request must fail.
	if err := oneClick(web.URL, true); err == nil || posts != 0 {
		t.Fatal("an untrusted certificate must stop the request")
	}
	if err := oneClick(web.URL, false); err == nil || !strings.Contains(err.Error(), "public internet") {
		t.Fatal(err)
	}
}

func TestUnsubMethod(t *testing.T) {
	for _, test := range []struct {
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
		unsub := unsubOf(&classify.Msg{Unsub: test.h, UnsubPost: test.post, AuthPass: test.pass}, test.group)
		if unsub == nil && test.method != "" || unsub != nil && (unsub.Method != test.method || unsub.Risky != test.risky) {
			t.Errorf("%+v: %+v", test, unsub)
		}
	}
}

func TestPublicAddress(t *testing.T) {
	for address, want := range map[string]bool{"8.8.8.8": true, "127.0.0.1": false, "10.0.0.1": false, "169.254.169.254": false, "::1": false, "100.64.0.1": false, "::ffff:192.168.0.1": false} {
		if public(net.ParseIP(address)) != want {
			t.Error(address)
		}
	}
}

// A bad outgoing server must not block reading.
func TestAddAccountNote(t *testing.T) {
	env, smtp := sendSetup(t)
	if err := env.srv.AddUser("new"); err != nil {
		t.Fatal(err)
	}
	account := store.Account{Kind: "work", Host: "localhost", Port: env.srv.Port, Security: "tls", Username: "new", FromAddr: "new@x.example", SMTPHost: "127.0.0.1", SMTPPort: smtp.Port, SMTPSecurity: "tls"}
	if note, err := env.a.AddAccount(account, demo.Password); err != nil || note != "" {
		t.Fatal(note, err)
	}
	acc, _ := env.st.Accounts()
	if got := acc[2]; got.SMTPPort != smtp.Port || got.FromAddr != "new@x.example" {
		t.Fatal(got)
	}
	if err := env.a.RemoveAccount(acc[2].ID); err != nil {
		t.Fatal(err)
	}
	account.SMTPPort = 1
	if note, err := env.a.AddAccount(account, demo.Password); err != nil || note == "" {
		t.Fatal(note, err)
	}
}

func TestDelete(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", bot, "Report number %d is ready", 3)
	if err := env.srv.Deliver("work", demo.Mail{From: bot, Subject: "Report number 9 is ready", Flagged: true}); err != nil {
		t.Fatal(err)
	}
	env.scan()
	found, err := env.a.List(Filter{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, item := range found.Items {
		ids = append(ids, item.ID)
	}
	result, err := env.a.DeleteMails(ids)
	if err != nil || result.Deleted != 3 || result.Archived != 0 || result.Skipped != 1 {
		t.Fatal(result, err)
	}
	env.count("work", "INBOX", 1)
	env.count("work", "Trash", 3)
	state, _ := env.a.State()
	if batch := state.Batches[0]; batch.To != store.ToTrash || batch.Automatic || batch.Moved != 3 {
		t.Fatal(batch)
	}
	if count, lost, err := env.a.Undo(state.Batches[0].ID); count != 3 || lost != 0 || err != nil {
		t.Fatal(count, lost, err)
	}
	env.count("work", "INBOX", 4)
	env.count("work", "Trash", 0)
}

// The settings can name a short user although the server wants the address.
func TestAddAccountFullAddress(t *testing.T) {
	env, smtp := sendSetup(t)
	if err := env.srv.AddUser("full@x.example"); err != nil {
		t.Fatal(err)
	}
	account := store.Account{Kind: "work", Host: "localhost", Port: env.srv.Port, Security: "tls", Username: "full", FromAddr: "full@x.example", SMTPHost: "127.0.0.1", SMTPPort: smtp.Port, SMTPSecurity: "tls"}
	if _, err := env.a.AddAccount(account, "wrong"); err == nil {
		t.Fatal("a wrong password must fail")
	}
	if _, err := env.a.AddAccount(account, demo.Password); err != nil {
		t.Fatal(err)
	}
	if acc, _ := env.st.Accounts(); acc[2].Username != "full@x.example" {
		t.Fatal(acc[2])
	}
	if _, err := env.a.AddAccount(account, demo.Password); err == nil {
		t.Fatal("the same account must not be added twice")
	}
}

func TestSortByHand(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	for _, text := range []string{"Big summer party", "New shoes are here today", "Your invoice is ready", "Hello"} {
		if err := env.srv.Deliver("work", demo.Mail{From: "Mia <mia@shop.example>", Subject: text}); err != nil {
			t.Fatal(err)
		}
	}
	env.scan()
	if _, row := env.row(People); row.Counts[1] != 4 {
		t.Fatal(row.Counts)
	}
	preview, err := env.a.PreviewPattern("mia@shop.example", "", "**", 0)
	if err != nil || preview.Count != 3 || preview.Total != 4 {
		t.Fatal(preview, err)
	}
	for _, bad := range []string{"", "** x", "? *"} {
		if _, err := env.a.MakePattern("mia@shop.example", bad, "archive", 0); err == nil {
			t.Fatal(bad)
		}
	}
	if result, err := env.a.MakePattern("mia@shop.example", "**", "archive", 0); err != nil || result.Archived != 3 {
		t.Fatal(result, err) // "invoice" is a signal word, so that mail stays
	}
	env.count("work", "INBOX", 1)
	// Move the sender through the groups.
	for _, test := range []struct {
		to    string
		group int
	}{{"Bank", Protected}, {"Suspicious", Suspicious}, {"People", People}, {"School", Protected}, {"Patterns", Single}} {
		if err := env.a.SetGroup("mia@shop.example", test.to); err != nil {
			t.Fatal(test, err)
		}
		env.row(test.group)
	}
	if env.a.SetGroup("mia@shop.example", "Nope") == nil || env.a.SetGroup("who@x.example", "People") == nil {
		t.Fatal("must fail")
	}
	// Spam, with undo.
	if err := env.a.SetGroup("mia@shop.example", "Suspicious"); err != nil {
		t.Fatal(err)
	}
	if result, err := env.a.MoveSuspicious(0, store.ToSpam); err != nil || result.Spam != 1 {
		t.Fatal(result, err)
	}
	env.count("work", "Spam", 1)
	state, _ := env.a.State()
	if count, _, err := env.a.Undo(state.Batches[0].ID); count != 1 || err != nil || state.Batches[0].To != store.ToSpam {
		t.Fatal(count, err)
	}
	env.count("work", "INBOX", 1)
}

// A suspicious sender goes to trash or spam, or to another group, but never to the archive.
func TestSuspiciousChoices(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", "PayPal <x@paypa1.com>", "Hello %d", 3)
	env.send("work", "GitHub <y@githud.com>", "Hi %d", 2)
	env.scan()
	state, row := env.row(Suspicious)
	for _, bad := range []string{"once", "always", "keep"} {
		if _, err := env.a.Decide(Request{state.Rev, row.Key, 0, bad, 0}); err == nil {
			t.Fatal(bad)
		}
	}
	first := row.Counts[1]
	if res := env.decide(Suspicious, 0, "trash"); res.Deleted != first || res.Archived+res.Spam+res.Skipped != 0 {
		t.Fatal(res)
	}
	env.count("work", "Trash", first)
	env.count("work", "Archive", 0)
	state, _ = env.a.State()
	if count, miss, err := env.a.Undo(state.Batches[0].ID); count != first || miss != 0 || err != nil {
		t.Fatal(count, miss, err)
	}
	if res, err := env.a.MoveSuspicious(0, store.ToTrash); err != nil || res.Deleted != 5 {
		t.Fatal(res, err)
	}
	state, _ = env.a.State()
	if count, _, err := env.a.Undo(state.Batches[0].ID); count != 5 || err != nil {
		t.Fatal(count, err)
	}
	if err := env.a.SetGroup("x@paypa1.com", "People"); err != nil {
		t.Fatal(err)
	}
	if _, oneRow := env.row(People); oneRow.Counts[1] != 3 {
		t.Fatal(oneRow.Counts)
	}
}

// A "delete always" rule takes only spam, at the click and at each scan.
func TestSweep(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	put := func(folder, from, subject string) {
		t.Helper()
		if err := env.srv.Deliver("work", demo.Mail{Folder: folder, From: from, Subject: subject}); err != nil {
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
	env.scan()
	see := func(field, sender, name, pat string, want int) {
		t.Helper()
		preview, err := env.a.PreviewSweep(SweepDraft{Field: field, Sender: sender, Name: name, Pattern: pat})
		if err != nil || preview.Count != want || preview.Total != 5 {
			t.Fatal(field, preview, err)
		}
	}
	see("sender", "a1@one.example", "", "**", 1)
	see("domain", "a1@one.example", "", "**", 2)
	see("name", "a1@one.example", "LUCKY", "**", 2) // Anna also writes to the inbox
	see("sender", "anna@y.example", "", "**", 1)    // but her address can be named
	see("any", "", "", "cheap pills today", 2)
	see("any", "", "", "**", 0)
	for _, bad := range []SweepDraft{{Field: "any", Pattern: "**"}, {Field: "name", Pattern: "**"}, {Field: "x", Sender: "a@b.c", Pattern: "**"}} {
		if _, err := env.a.MakeSweep(bad); err == nil {
			t.Fatal(bad)
		}
	}
	if result, err := env.a.MakeSweep(SweepDraft{Field: "name", Name: "Lucky", Pattern: "**"}); err != nil || result.Deleted != 2 || len(result.Errors) > 0 {
		t.Fatal(result, err)
	}
	env.count("work", "Trash", 2)
	env.count("work", "Spam", 3)
	env.count("work", "INBOX", 2)
	state, _ := env.a.State()
	if count, miss, err := env.a.Undo(state.Batches[0].ID); count != 2 || miss != 0 || err != nil {
		t.Fatal(count, miss, err)
	}
	env.count("work", "Spam", 5)
	// The next scan takes new spam, but not the mails that came back.
	put("Spam", "Lucky <e5@four.example>", "New prize")
	put("INBOX", "Lucky <f6@five.example>", "Real mail")
	if result := env.scan(); result.Deleted != 1 || result.Archived != 0 {
		t.Fatal(result)
	}
	env.count("work", "Spam", 5)
	env.count("work", "INBOX", 3)
	state, row := env.row(Spam)
	if res, err := env.a.Decide(Request{state.Rev, row.Key, 0, "trash", 0}); err != nil || res.Deleted == 0 {
		t.Fatal(res, err)
	}
	if err := env.a.DeleteSweep(state.Sweeps[0].ID); err != nil {
		t.Fatal(err)
	}
	put("Spam", "Lucky <g7@six.example>", "Again")
	if result := env.scan(); result.Deleted != 0 {
		t.Fatal(result)
	}
}

// The page shows the newest mails while the first scan still downloads.
func TestScanInParts(t *testing.T) {
	env := setup(t, imap.CapMove)
	env.send("work", "bot@build.example", "Build %d is ready", 3000)
	if err := env.srv.Deliver("work", demo.Mail{From: "bot@build.example", Subject: "The newest"}); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := env.a.Scan(); done <- err }()
	parts := map[int]bool{}
	for {
		select {
		case err := <-done:
			if err != nil || len(parts) == 0 {
				t.Fatal(parts, err)
			}
			if found, err := env.a.List(Filter{Limit: 1}); err != nil || found.Total != 3001 {
				t.Fatal(found, err)
			}
			return
		default:
		}
		oneFound, err := env.a.List(Filter{Query: "build", Limit: 1})
		if err != nil {
			t.Fatal(err)
		}
		if oneFound.Total > 0 && oneFound.Total < 3001 {
			parts[oneFound.Total] = true
			if found, err := env.a.List(Filter{Query: "newest", Limit: 1}); len(oneFound.Keys) == 0 || oneFound.Total%200 != 0 || err != nil || found.Total != 1 {
				t.Fatal(oneFound.Total, found, err)
			}
		}
	}
}

// A draft keeps its files, its addresses and its thread, and leaves the folder when it is sent.
func TestDraft(t *testing.T) {
	env, smtp := sendSetup(t)
	env.scan()
	file := []byte(strings.Repeat("\x00\xffbinary\r\n.\r\n", 9000))
	draft := Draft{Account: 1, Bcc: "Zoë <hidden@x.example>", Subject: "Zażółć", Text: "Half", Files: []mailbox.File{{Name: "Żółw 1.pdf", Data: file}, {Name: "note.eml", Data: []byte("x")}}}
	saved, err := env.a.SaveDraft(draft)
	if err != nil || saved.Note != "" {
		t.Fatal(saved, err)
	}
	open := func() (*Item, *mailbox.Body) {
		t.Helper()
		env.count("work", "Drafts", 1)
		found, err := env.a.Folder(1, "Drafts", "", 0)
		if err != nil || len(found.Items) != 1 {
			t.Fatal(found, err)
		}
		item, body, err := env.a.Read(found.Items[0].ID)
		if err != nil {
			t.Fatal(err)
		}
		return item, body
	}
	oneItem, oneBody := open()
	if saved.Draft != oneItem.ID {
		t.Fatal("a save must name the new draft", saved.Draft, oneItem.ID)
	}
	// Some servers do not tell the UID. Then the Message-ID finds the draft.
	env.a.reader.mu.Lock()
	err = env.a.use(1, func(session *mailbox.Session) error {
		valid, uid, err := session.Locate("Drafts", oneBody.MessageID)
		if valid != oneItem.msg.UIDValidity || uid != oneItem.msg.UID || uid == 0 {
			t.Error("not found", valid, uid, oneItem.msg.UID)
		}
		return err
	})
	env.a.reader.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if oneItem.Subject != "Zażółć" || oneBody.Text != "Half" || len(oneBody.Files) != 2 || oneBody.Files[0].Name != "Żółw 1.pdf" || !bytes.Equal(oneBody.Files[0].Data, file) || oneBody.Bcc[0] != "Zoë <hidden@x.example>" {
		t.Fatal(oneItem, oneBody.Text, oneBody.Bcc, len(oneBody.Files))
	}
	// The next copy keeps one file and adds one. The old copy goes to the trash.
	draft = Draft{Account: 1, Draft: oneItem.ID, Keep: []int{0}, To: "a@x.example", Bcc: "hidden@x.example", Subject: "Done", Text: "Full", Files: []mailbox.File{{Name: "b.txt", Data: []byte("b")}}}
	if _, err := env.a.SaveDraft(draft); err != nil {
		t.Fatal(err)
	}
	env.count("work", "Trash", 1)
	oneItem, oneBody = open()
	if len(oneBody.Files) != 2 || !bytes.Equal(oneBody.Files[0].Data, file) || oneBody.Files[1].Name != "b.txt" {
		t.Fatal(oneBody.Files)
	}
	draft.Draft, draft.Keep, draft.Files = oneItem.ID, []int{0, 1}, nil
	for _, bad := range []Draft{{Account: 1, Draft: oneItem.ID, Keep: []int{5}}, {Account: 2, Draft: oneItem.ID}, {Account: 1, Files: []mailbox.File{{Data: make([]byte, 20<<20+1)}}}} {
		if _, err := env.a.SaveDraft(bad); err == nil {
			t.Fatal(bad.Draft, bad.Keep)
		}
	}
	if sent, err := env.a.Send(draft); err != nil || sent.Note != "" {
		t.Fatal(sent, err)
	}
	env.count("work", "Drafts", 0)
	env.count("work", "Trash", 2)
	env.count("work", "Sent", 1)
	got, rcpt := smtp.Got()
	if len(got) != 1 || len(rcpt) != 2 || strings.Contains(got[0], "hidden@x") {
		t.Fatal(rcpt, len(got))
	}
	if body := mailbox.ParseBody([]byte(got[0])); body.Text != "Full" || len(body.Files) != 2 || !bytes.Equal(body.Files[0].Data, file) {
		t.Fatal(body.Text, len(body.Files))
	}
	// A mail in another folder is not a draft.
	oneFound, err := env.a.Folder(1, "Sent", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := env.a.DropDraft(oneFound.Items[0].ID); err == nil {
		t.Fatal("only drafts")
	}
	env.count("work", "Sent", 1)
}

func TestReplyDraftKeepsThread(t *testing.T) {
	env, smtp := sendSetup(t)
	env.send("work", "Anna <anna@x.example>", "Lunch %d?", 1)
	env.scan()
	found, _ := env.a.List(Filter{Limit: 1})
	_, body, err := env.a.Read(found.Items[0].ID)
	if err != nil || body.MessageID == "" {
		t.Fatal(body, err)
	}
	if _, err := env.a.SaveDraft(Draft{Account: 1, ReplyTo: found.Items[0].ID, To: "anna@x.example", Subject: "Re: Lunch", Text: "Yes"}); err != nil {
		t.Fatal(err)
	}
	oneFound, err := env.a.Folder(1, "Drafts", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.a.Send(Draft{Account: 1, Draft: oneFound.Items[0].ID, To: "anna@x.example", Subject: "Re: Lunch", Text: "Yes!"}); err != nil {
		t.Fatal(err)
	}
	got, _ := smtp.Got()
	if oneBody := mailbox.ParseBody([]byte(got[0])); oneBody.InReplyTo != body.MessageID || oneBody.References != "<"+body.MessageID+">" {
		t.Fatal(oneBody.InReplyTo, oneBody.References)
	}
}
