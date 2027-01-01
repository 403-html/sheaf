package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/search"
	"github.com/403-html/sheaf/internal/shelves"
	"github.com/403-html/sheaf/internal/store"
)

// no makes the server refuse a command for a folder.
func (e *env) no(command, folder string) {
	e.srv.Stop(func(asked, name string) error {
		if asked == command && name == folder {
			return demo.No("not allowed")
		}
		return nil
	})
}

// other gives a second connection to the first account, like another mail program.
func (e *env) other() *mailbox.Session {
	e.t.Helper()
	session, err := mailbox.Open(mailbox.Config{Host: "127.0.0.1", Port: e.srv.Port, Security: "insecure", Username: "work", Password: demo.Password})
	e.must(err)
	e.t.Cleanup(session.Close)
	return session
}

func (e *env) bank() {
	e.t.Helper()
	e.must(e.st.SetRule(store.Rule{Sender: "news@shop.example", Pattern: "**", Action: groups.ToGroup + "Bank"}))
}

const shop = "Shop <news@shop.example>"

func toBank(account int64) shelves.Shelving {
	return shelves.Shelving{Account: account, Group: "Bank", Folder: "Money"}
}

func TestUndoWithoutOldFolder(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.must(env.srv.AddFolder("work", "Firm"))
	env.put(demo.Mail{Folder: "Firm", From: bot, Subject: "Hello"})
	env.scan()
	_, err := env.move("archive", []int64{env.newest().ID})
	env.must(err)
	env.must(env.other().RemoveFolder("Firm"))
	env.no("CREATE", "Firm")
	state, _ := env.a.State()
	if restored, missing, err := env.undo(state.Batches[0].ID); restored != 0 || missing != 1 || err == nil {
		t.Error(restored, missing, err)
	}
	env.srv.Stop(nil)
	if restored, missing, err := env.undo(state.Batches[0].ID); restored != 1 || missing != 0 || err != nil {
		t.Error("the next try works", restored, missing, err)
	}
}

func (e *env) newest() *core.Item {
	e.t.Helper()
	found, err := e.a.List(search.Filter{Limit: 1})
	e.must(err)
	return found.Items[0]
}

// After the move the server says nothing useful. The next scan settles what really happened.
func TestFolderClosesAfterMove(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", bot, "Report number %d is ready", 4)
	env.scan()
	env.closeAfterMove()
	result, err := env.result(Step{Do: "archive", IDs: env.ids(groups.Patterned)})
	if err != nil || result.Archived != 0 || !slices.Equal(result.Errors, []string{"work: imap: NO busy"}) {
		t.Error(result, err)
	}
	env.srv.Stop(nil)
	env.scan()
	state, _ := env.a.State()
	if restored, missing, err := env.undo(state.Batches[0].ID); restored != 4 || missing != 0 || err != nil {
		t.Error(restored, missing, err)
	}
}

// closeAfterMove refuses the inbox after a move.
func (e *env) closeAfterMove() {
	isMoved := false
	e.srv.Stop(func(command, folder string) error {
		isMoved = isMoved || command == "MOVE"
		if isMoved && command == "SELECT" && folder == "INBOX" {
			return demo.No("busy")
		}
		return nil
	})
}

func TestScanAfterUndoFails(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", bot, "Report number %d is ready", 4)
	env.scan()
	env.decide(groups.Patterned, 1, "once")
	state, _ := env.a.State()
	env.closeAfterMove()
	result, err := env.result(Step{Do: "undo", ID: state.Batches[0].ID})
	if err != nil || result.Restored != 4 || !slices.Equal(result.Errors, []string{"work: imap: NO busy"}) {
		t.Error("the mails are back, but the list is old:", result, err)
	}
}

func TestScanWithMissingFolders(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.must(env.srv.AddFolder("work", "Firm"))
	env.put(demo.Mail{Folder: "Firm", From: bot, Subject: "Hello"})
	env.put(demo.Mail{From: bot, Subject: "Hi"})
	env.no("SELECT", "Firm")
	env.must(env.st.SetFolders(1, "Gone", "Spamverdacht", ""))
	env.scan() // one closed folder and no archive must not stop it
	if got := len(env.allMails()); got != 1 {
		t.Error("mails:", got)
	}
	account := env.work()
	for _, folder := range account.Folders {
		if folder.Name == "Spam" && folder.Role != "" || folder.Name == "Spamverdacht" && folder.Role != mailbox.RoleSpam {
			t.Error("the choice of the user counts", folder)
		}
	}
	// A move from a folder that is gone is over.
	batch, err := env.st.NewBatch(1, "x", "", false, store.ToArchive)
	env.must(err)
	env.must(env.st.LogPending(batch, 1, "Archive", []*classify.Msg{{MessageID: "a@b.c", Folder: "Old", UIDValidity: 1, UID: 1}}))
	env.scan()
	if open, err := env.st.Unsettled(1); len(open) != 0 || err != nil {
		t.Error(open, err)
	}
	env.srv.Stop(func(command, folder string) error {
		if command == "SELECT" && folder == "INBOX" {
			return demo.No("busy")
		}
		return nil
	})
	if result, err := env.a.Scan(); err != nil || len(result.Errors) != 2 {
		t.Error("the inbox is needed", result, err)
	}
}

func (e *env) allMails() []*classify.Msg {
	e.t.Helper()
	all, err := e.st.Messages(store.Inbox)
	e.must(err)
	return all
}

// Another mail program reads a mail and takes a spam mail away during the scan.
func TestChangesFromOutside(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.put(demo.Mail{From: bot, Subject: "Hello"})
	env.scan()
	other := env.other()
	msg := env.newest().Msg
	env.must(other.SetFlag("INBOX", msg.UIDValidity, []uint32{msg.UID}, true, true))
	env.scan()
	if !env.newest().Seen {
		t.Error("the mail is read")
	}
	env.put(demo.Mail{Folder: "Spam", From: "a@junk.example", Subject: "x"})
	box, err := other.Folder("Spam", false)
	env.must(err)
	opened := 0
	env.srv.Stop(func(command, folder string) error {
		if command == "SELECT" && folder == "Spam" {
			if opened++; opened == 2 { // the scan now wants to read the text
				for uid := range box.All {
					_, _, err = other.Transfer([]uint32{uid}, "Trash")
				}
			}
		}
		return nil
	})
	env.scan()
	if env.must(err); opened < 2 {
		t.Error("the text was not read", opened)
	}
}

func TestFoldersWithoutConnection(t *testing.T) {
	env := setup(t)
	env.must(env.st.SetFolders(1, "", "", "Firm\nShop"))
	if folders, err := env.a.Folders(1); err != nil || !slices.Equal(folders.RulesOff, []string{"Firm", "Shop"}) {
		t.Error(folders, err)
	}
	env.a.Reader.Close(1)
	env.a.Secrets = noPassword{}
	if folders, err := env.a.Folders(1); err == nil || folders.Spam == nil {
		t.Error("the page needs a list", folders, err)
	}
	if typedPassword(gmailHost, "ab cd ef") != "abcdef" || typedPassword("imap.x.example", "ab cd") != "ab cd" {
		t.Error("only Google shows spaces that do not count")
	}
}

// The user leaves the senders, and the list of them has always the same order.
func TestLeftInOrder(t *testing.T) {
	env := setup(t)
	env.scan()
	for _, sender := range []string{"c@x.example", "a@x.example", "b@x.example"} {
		env.must(env.st.AddUnsub("work", sender))
	}
	state, _ := env.a.State()
	got := ""
	for _, left := range state.Left {
		got += left.Sender[:1]
	}
	if got != "abc" {
		t.Error(got)
	}
}

func TestManyOpenMails(t *testing.T) {
	env := setup(t)
	env.send("work", bot, "Report number %d is ready", 10)
	env.scan()
	ids := env.ids(groups.Patterned)
	for _, id := range append(ids, ids[0]) {
		if _, body, err := env.a.Read(id); err != nil || body.Text == "" {
			t.Fatal(body, err)
		}
	}
	// Two pages open the same mail. Only the first one asks the server.
	env.a.Reader.Mu.Lock()
	done := make(chan *mailbox.Body, 2)
	for range 2 {
		go func() { _, body, _ := env.a.Read(ids[1]); done <- body }()
	}
	_, other, err := env.a.Read(ids[0])
	env.must(err)
	time.Sleep(50 * time.Millisecond)
	env.a.Reader.Mu.Unlock()
	if first, second := <-done, <-done; first == nil || first != second || first == other {
		t.Error("read two times")
	}
}

func TestSpamFromFolder(t *testing.T) {
	env := setup(t)
	env.put(demo.Mail{Folder: "Spam", From: "Anna Fox <anna.fox@home.example>", Subject: "Hi"})
	env.scan()
	found, err := env.a.Folder(1, "Spam", "", 0)
	if err != nil || len(found.Items) != 1 || found.Items[0].Warn == "" {
		t.Fatal(found, err)
	}
	if items, err := env.a.Thread(t.Context(), found.Items[0].ID); len(items) != 0 || err != nil {
		t.Error("no conversation for spam", items, err)
	}
}

// A sender without a dot is not an entry for a list, so the lock stays. This must still end.
func TestUnlockOddSender(t *testing.T) {
	env := setup(t)
	env.send("work", "Jobs <info@localhost>", "Udział w rekrutacji numer %d", 4)
	env.scan()
	_, row := env.row(groups.Patterned)
	env.must(env.a.Unlock(row))
	if policy, _ := env.st.Policy(); !slices.Contains(policy["HR"].Except, "info@localhost") {
		t.Error(policy["HR"])
	}
}

func TestPlaceOfBrokenAccount(t *testing.T) {
	env := setup(t)
	env.put(demo.Mail{Folder: "Sent", From: "me@x.example", Subject: "Hello"})
	env.scan()
	env.a.HangUp()
	env.a.Secrets = onlyWork{}
	found, err := env.a.Place("sent", 0, "", nil)
	if err != nil || len(found.Items) != 1 || len(found.Errors) != 1 || !strings.HasPrefix(found.Errors[0], "private: ") {
		t.Error(found, err)
	}
	if _, err := env.a.Place("sent", 2, "", nil); err == nil || !strings.HasPrefix(err.Error(), "private: ") {
		t.Error("no account answers", err)
	}
}

// Similar mails keep the order that the user wants.
func TestNearInOrder(t *testing.T) {
	env := setup(t)
	for i, name := range []string{"Carl", "Anna", "Ben"} {
		env.put(demo.Mail{From: fmt.Sprintf("%s <%s@x.example>", name, strings.ToLower(name)), Subject: "Report", At: time.Now().Add(time.Duration(i) * time.Minute)})
	}
	env.scan()
	found, err := env.a.List(search.Filter{Query: "reprot", Limit: 9, Near: true, Sort: "from", Asc: true})
	if err != nil || !found.Near || len(found.Items) != 3 || found.Items[0].Name != "Anna" || found.Items[2].Name != "Carl" {
		t.Error(found, err)
	}
}

func TestInsideLimits(t *testing.T) {
	env := setup(t)
	for i := range 25 {
		env.put(demo.Mail{From: bot, Subject: fmt.Sprint("Mail ", i), Extra: "X-Note: walrus\r\n", Body: "\r\nHi"})
	}
	env.scan()
	if found, err := env.a.Inside(t.Context(), search.Filter{Query: "wa"}); err != nil || found.Total != 0 {
		t.Error("too short", found, err)
	}
	if found, err := env.a.Inside(t.Context(), search.Filter{Query: "walrus"}); err != nil || found.Total != 0 {
		t.Error("a word in the header of each mail tells nothing", found.Total, err)
	}
	gone, leave := context.WithCancel(t.Context())
	leave()
	if _, err := env.a.Inside(gone, search.Filter{Query: "walrus"}); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	env.a.HangUp()
	env.a.Threads.Close(1)
	env.a.Secrets = noPassword{}
	if found, err := env.a.Inside(t.Context(), search.Filter{Query: "walrus"}); err != nil || len(found.Errors) != 1 || !strings.HasPrefix(found.Errors[0], "work: ") {
		t.Error(found, err)
	}
}

// One slow folder must not hide the mails of the others, and the user can leave at any time.
func TestThreadWithSlowFolder(t *testing.T) {
	env := setup(t)
	env.put(demo.Mail{From: "Anna Fox <anna.fox@x.example>", Subject: "Lunch", At: time.Now().Add(-time.Hour), NoID: true, Extra: "Message-ID: <first@x.example>\r\n"})
	env.put(demo.Mail{From: "Anna Fox <anna.fox@x.example>", Subject: "Re: Lunch", Extra: "References: <first@x.example>\r\n"})
	env.put(demo.Mail{Folder: "Sent", From: "me@x.example", Subject: "Re: Lunch", Extra: "References: <first@x.example>\r\n"})
	env.scan()
	id := env.newest().ID
	if items, err := env.a.Thread(t.Context(), id); err != nil || len(items) != 3 {
		t.Fatal(len(items), err)
	}
	release := make(chan struct{})
	hold := func(onHold func()) {
		env.srv.Stop(func(command, folder string) error {
			if command == "SELECT" && folder == "Sent" {
				onHold()
				<-release
			}
			return nil
		})
	}
	hold(func() {})
	env.a.FolderTime = 200 * time.Millisecond
	if items, err := env.a.Thread(t.Context(), id); err != nil || len(items) != 2 {
		t.Error("the inbox still answers", len(items), err)
	}
	env.a.FolderTime = time.Minute
	ctx, leave := context.WithCancel(t.Context())
	hold(leave)
	if _, err := env.a.Thread(ctx, id); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	env.srv.Stop(nil)
	close(release)
}

// A long conversation asks only for some mails, and a mail in two folders shows once.
func TestLongThread(t *testing.T) {
	env := setup(t)
	env.must(env.srv.AddFolder("work", "Archive"))
	refs := ""
	for i := range 15 {
		refs += fmt.Sprintf(" <part-%02d@x.example>", i)
	}
	for _, folder := range []string{"", "Archive"} {
		env.put(demo.Mail{Folder: folder, From: "Anna Fox <anna.fox@x.example>", Subject: "First", At: time.Now().Add(-time.Hour), NoID: true, Extra: "Message-ID: <part-00@x.example>\r\n"})
	}
	env.put(demo.Mail{From: "Anna Fox <anna.fox@x.example>", Subject: "Last", Extra: "References:" + refs + "\r\n"})
	env.scan()
	if items, err := env.a.Thread(t.Context(), env.newest().ID); err != nil || len(items) != 2 || items[0].Subject != "First" {
		t.Error(len(items), err)
	}
}

func TestShelveOfBrokenAccount(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", shop, "Order %d", 2)
	env.scan()
	env.bank()
	env.a.HangUp()
	env.a.Secrets = onlyWork{}
	result, err := env.a.Shelve([]shelves.Shelving{toBank(1), toBank(2)}, false)
	if err != nil || result.Filed != 2 || len(result.Errors) != 1 || !strings.HasPrefix(result.Errors[0], "private: ") {
		t.Error(result, err)
	}
}

func TestShelveRefused(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", shop, "Order %d", 2)
	env.must(env.srv.AddFolder("work", "Old"))
	env.put(demo.Mail{Folder: "Old", From: "Ola <ola@home.example>", Subject: "Hi"})
	env.scan()
	env.bank()
	shelve := func(isTidy bool, piece string) *core.Result {
		t.Helper()
		result, err := env.a.Shelve([]shelves.Shelving{toBank(1)}, isTidy)
		if text := strings.Join(result.Errors, "\n"); err != nil || (piece == "") != (text == "") || !strings.Contains(text, piece) {
			t.Error(piece, result, err)
		}
		return result
	}
	env.no("MOVE", "Money")
	shelve(true, "work, Money: ")
	env.count("work", "Old", 1) // after an error, the old folders stay
	env.no("MOVE", "INBOX")
	shelve(true, "work: ")
	env.count("work", "Old", 1)
	env.srv.Stop(func(command, _ string) error {
		if command == "DELETE" {
			return &imap.Error{Type: imap.StatusResponseTypeBad, Text: "what?"}
		}
		return nil
	})
	shelve(true, "work: ")
	env.no("DELETE", "Old")
	if result := shelve(true, ""); !slices.Equal(result.Kept, []string{"Old"}) || result.Folders != 0 {
		t.Error("the page must say which folder stays", result)
	}
	env.no("SELECT", "INBOX")
	shelve(false, "work: ")
}

// A second folder for sent mail goes only if it is empty.
func TestDoubleFolderWithMail(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.must(env.srv.AddFolder("work", "Sent Mail"))
	env.put(demo.Mail{Folder: "Sent Mail", From: "me@x.example", Subject: "Hi"})
	env.scan()
	if result, err := env.a.Shelve([]shelves.Shelving{toBank(1)}, true); err != nil || result.Folders != 0 || len(result.Errors) > 0 {
		t.Error(result, err)
	}
	env.count("work", "Sent Mail", 1)
}

// Mail without an id cannot come back after a move, so it stays where it is.
func TestShelvesWithoutID(t *testing.T) {
	env := setup(t)
	env.must(env.other().RemoveFolder("Sent"))
	env.must(env.srv.AddFolder("work", "Firm"))
	env.put(demo.Mail{From: shop, Subject: "Order", NoID: true})
	env.put(demo.Mail{Folder: "Firm", From: "me@demo.example", Subject: "Offer"})
	account := env.work()
	account.FromAddr = "me@demo.example"
	env.must(env.st.SetSending(account))
	env.scan()
	env.bank()
	list, err := env.a.Shelves()
	env.must(err)
	for _, shelf := range list {
		if want := shelf.Group == "" && shelf.Account == 1; want != (len(shelf.Places) > 0) {
			t.Error(shelf)
		}
	}
	if _, err := env.a.Shelve([]shelves.Shelving{{Account: 1, Group: groups.OwnMail}}, false); !errors.Is(err, core.ErrFolder) {
		t.Error("there is no folder for sent mail", err)
	}
}

func TestFileNewWithoutGroup(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", shop, "Order %d", 1)
	env.scan()
	env.bank()
	_, err := env.a.Shelve([]shelves.Shelving{toBank(1)}, false)
	env.must(err)
	env.must(env.st.SetPref("file", "1"))
	env.must(env.st.SetBuiltin("Bank", classify.Builtin{Off: true}))
	env.send("work", shop, "Order 9%d", 1)
	env.scan()
	env.count("work", "INBOX", 1)
	env.count("work", "Money", 1)
}
