package app

import (
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/compose"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/mailbox"
)

func TestMailNeedsAddress(t *testing.T) {
	env, _ := sendSetup(t)
	if _, err := env.a.Queue(compose.Draft{Account: 1, Subject: "Hi"}); err == nil || err.Error() != "Add an address" {
		t.Error(err)
	}
	env.a.Wait = time.Minute
	queued, err := env.a.Queue(compose.Draft{Account: 1, To: "ben@x.example"})
	env.must(err)
	defer env.a.StopSend(queued.ID)
	if _, err := env.a.Queue(compose.Draft{Account: 1, Draft: 7, To: "ben@x.example"}); err == nil {
		t.Error("this draft does not exist")
	}
}

// The same draft cannot go out two times.
func TestDraftIsOnItsWay(t *testing.T) {
	env, smtp := sendSetup(t)
	env.scan()
	saved, err := env.a.SaveDraft(compose.Draft{Account: 1, To: "ben@x.example", Subject: "Hi"})
	env.must(err)
	draft := compose.Draft{Account: 1, Draft: saved.Draft, To: "ben@x.example", Subject: "Hi"}
	env.a.Wait = time.Minute
	_, err = env.a.Queue(draft)
	env.must(err)
	if _, err := env.a.Queue(draft); err == nil || err.Error() != "This mail is already on its way" {
		t.Error(err)
	}
	env.no("MOVE", "Trash") // the draft cannot go, but the mail is out
	env.a.Flush()
	if got, _ := smtp.Got(); len(got) != 1 {
		t.Error(len(got))
	}
	env.count("work", "Drafts", 1)
}

func TestOldDraftStays(t *testing.T) {
	env, _ := sendSetup(t)
	env.scan()
	draft := compose.Draft{Account: 1, To: "ben@x.example", Subject: "Hi"}
	saved, err := env.a.SaveDraft(draft)
	env.must(err)
	env.no("MOVE", "Trash")
	draft.Draft = saved.Draft
	if saved, err := env.a.SaveDraft(draft); err != nil || saved.Note != "Saved, but the old draft is still there" {
		t.Error(saved, err)
	}
	if sent, err := env.mail(draft); err != nil || sent.Note != "Sent, but the draft is still there" {
		t.Error(sent, err)
	}
	env.srv.Stop(nil)
	env.must(env.a.DropDraft(saved.Draft))
	env.count("work", "Drafts", 1)
}

func TestNoDraftsFolder(t *testing.T) {
	env, _ := sendSetup(t)
	env.must(env.other().RemoveFolder("Drafts"))
	env.scan()
	if _, err := env.a.SaveDraft(compose.Draft{Account: 1, Subject: "Hi"}); err == nil || err.Error() != "This account has no drafts folder" {
		t.Error(err)
	}
	env.must(env.st.AddUnsaved(1, []byte("Subject: Hi\r\n\r\nHi")))
	if result, err := env.a.Scan(); err != nil || len(result.Errors) != 1 || result.Errors[0] != "work: This account has no drafts folder" {
		t.Error(result, err)
	}
	if kept, _ := env.st.Unsaved(1); len(kept) != 1 {
		t.Error("the text must stay on this computer", len(kept))
	}
}

// This server does not tell the number of a new mail, so Sheaf looks for it.
func TestDraftWithoutNumber(t *testing.T) {
	env := setup(t, imap.CapMove)
	account := env.work()
	account.FromAddr = "me@example.com"
	env.must(env.st.SetSending(account))
	env.scan()
	saved, err := env.a.SaveDraft(compose.Draft{Account: 1, Subject: "Hi"})
	if err != nil || saved.Draft == 0 {
		t.Error(saved, err)
	}
}

// The connection broke while nobody used it. The copy in Sent must still be there, and only one.
func TestSendAfterBreak(t *testing.T) {
	env, _ := sendSetup(t)
	env.send("work", bot, "Hello %d", 1)
	env.scan()
	_, _, err := env.a.Read(env.newest().ID)
	env.must(err)
	env.a.Reader.Mu.Lock()
	env.must(env.a.Use(1, func(session *mailbox.Session) error { session.Cut(); return nil }))
	env.a.Reader.Mu.Unlock()
	if sent, err := env.mail(compose.Draft{Account: 1, To: "ben@x.example", Subject: "Hi"}); err != nil || sent.Note != "" {
		t.Error(sent, err)
	}
	env.count("work", "Sent", 1)
}

// Gmail saves its own copy of a sent mail.
func TestSendAtGmail(t *testing.T) {
	was := mailbox.GmailCap
	mailbox.GmailCap = imap.CapUIDPlus
	defer func() { mailbox.GmailCap = was }()
	env, smtp := sendSetup(t)
	env.scan()
	if sent, err := env.mail(compose.Draft{Account: 1, To: "ben@x.example", Subject: "Hi"}); err != nil || sent.Note != "" {
		t.Error(sent, err)
	}
	if got, _ := smtp.Got(); len(got) != 1 {
		t.Error(len(got))
	}
	env.count("work", "Sent", 0)
}

func TestLeaveSenders(t *testing.T) {
	env, smtp := sendSetup(t)
	const pass = "Authentication-Results: mx; dmarc=pass\r\n"
	for i, mail := range []demo.Mail{
		{Folder: "Spam", From: "risky@one.example", Subject: "x", Extra: "List-Unsubscribe: <https://one.example/x>\r\n"},
		{From: "text@two.example", Subject: "x", Extra: pass + "List-Unsubscribe: <mailto:out@two.example?subject=stop&body=please+go>\r\n"},
		{Folder: "Spam", From: "risky@three.example", Subject: "x", Extra: "List-Unsubscribe: <https://three.example/x>\r\n"},
		{From: "post@four.example", Subject: "x", Extra: pass + "List-Unsubscribe: <https://127.0.0.1:1/x>\r\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n"},
		{From: "none@five.example", Subject: "x", Body: "\r\nHello"},
		{From: "link@six.example", Subject: "x", Body: "\r\nTo unsubscribe:\r\nhttps://six.example/bye?id=1\r\n"},
	} {
		mail.At = time.Now().Add(time.Duration(i) * time.Minute)
		env.put(mail)
	}
	env.scan()
	leaves, err := env.a.Unsubscribable()
	env.must(err)
	order, ids := "", map[string]int64{}
	for _, leave := range leaves {
		order += map[bool]string{true: "risky ", false: "safe "}[leave.Unsub.Risky]
		ids[leave.Sender] = leave.ID
	}
	if order != "safe safe risky risky " {
		t.Fatal(order)
	}
	env.must(env.a.Unsubscribe(ids["text@two.example"], false))
	if got, _ := smtp.Got(); len(got) != 1 || !strings.Contains(got[0], "Subject: stop") || !strings.Contains(got[0], "please+go") {
		t.Error(got)
	}
	if err := env.a.Unsubscribe(ids["post@four.example"], false); err == nil || !strings.HasPrefix(err.Error(), "Unsubscribe failed") {
		t.Error("the page did not answer", err)
	}
	for _, msg := range env.allMails() {
		switch msg.FromAddr {
		case "none@five.example":
			if err := env.a.Unsubscribe(msg.ID, false); err == nil || err.Error() != "This mail has no unsubscribe link" {
				t.Error(err)
			}
		case "link@six.example": // the link is only in the text of the mail
			env.must(env.a.Unsubscribe(msg.ID, false))
		}
	}
	state, _ := env.a.State()
	if len(state.Left) != 2 {
		t.Error(state.Left)
	}
}

func TestLeaveWithoutOwnAddress(t *testing.T) {
	env := setup(t)
	env.put(demo.Mail{From: "a@shop.example", Subject: "x", Extra: "Authentication-Results: mx; dmarc=pass\r\nList-Unsubscribe: <mailto:out@shop.example>\r\n"})
	env.scan()
	if err := env.a.Unsubscribe(env.newest().ID, false); err == nil || err.Error() != "Set your address in Accounts first" {
		t.Error(err)
	}
}
