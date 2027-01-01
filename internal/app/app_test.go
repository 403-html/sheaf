package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/compose"
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/moves"
	"github.com/403-html/sheaf/internal/search"
	"github.com/403-html/sheaf/internal/store"
)

type secrets struct{}

func (secrets) Get(string) (string, error) { return demo.Password, nil }

func (secrets) Set(string, string) error { return nil }

func (secrets) Delete(string) error { return nil }

type env struct {
	t   *testing.T
	a   *App
	st  *store.Store
	srv *demo.Server
	db  string // the file of the store
}

func setup(t *testing.T, caps ...imap.Cap) *env {
	t.Helper()
	srv, err := demo.Start(caps...)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "t.db")
	storage, err := store.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { storage.Close(); srv.Close() })
	oneEnv := &env{t, New(storage, secrets{}, true), storage, srv, file}
	for _, key := range []string{"work", "private"} {
		if err := srv.AddUser(key); err != nil {
			t.Fatal(err)
		}
		if err := storage.AddAccount(&store.Account{Name: key, Kind: key, Host: "127.0.0.1", Port: srv.Port, Security: "tls", Username: key}); err != nil {
			t.Fatal(err)
		}
	}
	return oneEnv
}

func (e *env) send(user, from, subj string, count int) {
	e.t.Helper()
	for i := range count {
		if err := e.srv.Deliver(user, demo.Mail{From: from, Subject: fmt.Sprintf(subj, i)}); err != nil {
			e.t.Fatal(err)
		}
	}
}

// step sends one step like the page. An error is in the result, or in err.
func (e *env) step(step Step) (*core.Result, error) {
	e.t.Helper()
	results, err := e.a.Batch([]Step{step})
	if err != nil {
		e.t.Fatal(err)
	}
	if len(results[0].Errors) > 0 {
		err = errors.New(results[0].Errors[0])
	}
	return results[0], err
}

func (e *env) undo(batch int64) (restored, missing int, err error) {
	e.t.Helper()
	result, err := e.step(Step{Do: "undo", ID: batch})
	return result.Restored, result.Missing, err
}

func (e *env) move(how string, ids []int64) (*core.Result, error) {
	e.t.Helper()
	return e.step(Step{Do: how, IDs: ids})
}

// ids returns the mails of a group.
func (e *env) ids(group int) (ids []int64) {
	e.t.Helper()
	found, err := e.a.List(search.Filter{Group: group, Limit: 100})
	if err != nil {
		e.t.Fatal(err)
	}
	for _, item := range found.Items {
		ids = append(ids, item.ID)
	}
	return ids
}

// mail sends a mail without the time for a stop.
func (e *env) mail(draft compose.Draft) (*compose.Sent, error) {
	e.t.Helper()
	wait := e.a.Wait
	e.a.Wait = 100 * time.Millisecond
	queued, err := e.a.Queue(draft)
	e.a.Wait = wait
	if err != nil {
		return nil, err
	}
	return e.a.WaitSend(context.Background(), queued.ID)
}

func (e *env) scan() *core.Result {
	e.t.Helper()
	result, err := e.a.Scan()
	if err != nil || len(result.Errors) > 0 {
		e.t.Fatal(result, err)
	}
	return result
}

func (e *env) row(group int) (*State, *groups.Row) {
	e.t.Helper()
	state, err := e.a.State()
	if err != nil {
		e.t.Fatal(err)
	}
	for _, row := range state.Rows {
		if row.Group == group {
			return state, row
		}
	}
	e.t.Fatalf("no row in group %d", group)
	return nil, nil
}

func (e *env) decide(group int, account int64, action string) *core.Result {
	e.t.Helper()
	state, row := e.row(group)
	res, err := e.a.Decide(moves.Request{Rev: state.Rev, Key: row.Key, Account: account, Action: action, Seen: 0})
	if err != nil || len(res.Errors) > 0 {
		e.t.Fatal(res, err)
	}
	return res
}

func (e *env) count(user, folder string, want int) {
	e.t.Helper()
	if got := e.srv.Count(user, folder); got != want {
		e.t.Fatalf("%s/%s has %d mails, want %d", user, folder, got, want)
	}
}

const bot = "Bot <bot@x.example>"

func TestArchiveUndo(t *testing.T) {
	for name, caps := range map[string][]imap.Cap{
		"move":         {imap.CapMove, imap.CapUIDPlus},
		"move only":    {imap.CapMove},
		"uidplus only": {imap.CapUIDPlus},
	} {
		t.Run(name, func(t *testing.T) {
			env := setup(t, caps...)
			env.send("work", bot, "Report number %d is ready", 5)
			env.send("private", bot, "Report number %d is ready", 4)
			env.scan()
			// One row covers both accounts, but the decision covers one.
			if _, row := env.row(groups.Patterned); row.Counts[1] != 5 || row.Counts[2] != 4 {
				t.Fatal(row.Counts)
			}
			if result := env.decide(groups.Patterned, 1, "always"); result.Archived != 5 {
				t.Fatal(result)
			}
			env.count("work", "INBOX", 0)
			env.count("work", "Archive", 5)
			env.count("private", "INBOX", 4)

			env.send("work", bot, "Report number %d is ready", 1)
			env.send("work", bot, "Report number %d has failed", 1)
			if result := env.scan(); result.Archived != 1 {
				t.Fatal(result)
			}
			env.count("work", "INBOX", 1)

			state, _ := env.a.State()
			for _, batch := range state.Batches {
				if _, miss, err := env.undo(batch.ID); err != nil || miss != 0 {
					t.Fatal(miss, err)
				}
			}
			env.count("work", "INBOX", 7)
			env.count("work", "Archive", 0)
			// The rule must not move mail that the user put back.
			if result := env.scan(); result.Archived != 0 {
				t.Fatal(result)
			}
		})
	}
}

func TestNoSafeMove(t *testing.T) {
	env := setup(t)
	env.send("work", bot, "Report number %d is ready", 3)
	env.scan()
	state, row := env.row(groups.Patterned)
	res, err := env.a.Decide(moves.Request{Rev: state.Rev, Key: row.Key, Account: 1, Action: "once", Seen: 0})
	if err != nil || len(res.Errors) != 1 || res.Archived != 0 {
		t.Fatal(res, err)
	}
	env.count("work", "INBOX", 3)
	if _, err := env.a.AddAccount(store.Account{Kind: "work", Host: "localhost", Port: env.srv.Port, Security: "tls", Username: "work"}, demo.Password); !errors.Is(err, mailbox.ErrUnsafe) {
		t.Fatal(err)
	}
}

func TestNeverAutomatic(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", bot, "Report number %d is ready", 3)
	env.scan()
	env.decide(groups.Patterned, 0, "always")
	// Same sender and pattern, but starred, without an ID, or with a failed check.
	for _, mail := range []demo.Mail{
		{From: bot, Subject: "Report number 9 is ready", Flagged: true},
		{From: bot, Subject: "Report number 9 is ready", NoID: true},
		{From: bot, Subject: "Report number 9 is ready", Extra: "Authentication-Results: mx; dmarc=fail\r\n"},
	} {
		if err := env.srv.Deliver("work", mail); err != nil {
			t.Fatal(err)
		}
	}
	env.send("work", "GitHub <noreply@github.com>", "Your login code is 12345%d", 5)
	env.send("work", "Anna <anna@y.example>", "Report number %d is ready", 5)
	// Even a stored rule must not move protected mail.
	if err := env.st.SetRule(store.Rule{Sender: "noreply@github.com", Pattern: "your login code is *", Action: "archive"}); err != nil {
		t.Fatal(err)
	}
	if result := env.scan(); result.Archived != 0 {
		t.Fatal(result)
	}
	env.count("work", "INBOX", 13)
	// The page tells why. The group has only what the user puts there.
	state, row := env.row(groups.Patterned)
	for _, first := range state.Rows {
		if first.Group == groups.Protected {
			t.Fatal("a guess is in the group", first.Sender)
		}
		if first.Sender == "noreply@github.com" {
			row = first
		}
	}
	if row.Locked != 5 || !slices.Equal(row.Locks, []string{"Security"}) || len(row.LockedBy) == 0 {
		t.Fatal(row.Locked, row.Locks, row.LockedBy)
	}
	// A click on the row does not unlock login codes.
	if res, err := env.a.Decide(moves.Request{Rev: state.Rev, Key: row.Key, Account: 1, Action: "always", Seen: 0}); err != nil || res.Archived != 0 || res.Locked != 5 {
		t.Fatal(res, err)
	}
	env.count("work", "INBOX", 13)
	if err := env.a.SetGroup("noreply@github.com", "Security"); err != nil {
		t.Fatal(err)
	}
	state, row = env.row(groups.Protected)
	if _, err := env.a.Decide(moves.Request{Rev: state.Rev, Key: row.Key, Account: 1, Action: "always", Seen: 0}); err == nil {
		t.Fatal("protected mail must not accept a rule")
	}
	state, row = env.row(groups.Suspicious)
	if _, err := env.a.Decide(moves.Request{Rev: state.Rev, Key: row.Key, Account: 1, Action: "once", Seen: 0}); err == nil {
		t.Fatal("suspicious mail must not move")
	}
	if _, err := env.a.Decide(moves.Request{Rev: state.Rev - 1, Key: row.Key, Account: 1, Action: "checked", Seen: 0}); !errors.Is(err, core.ErrStale) {
		t.Fatal(err)
	}
}

// A crash after the move leaves a pending entry. The next scan settles it.
func TestCrashAfterMove(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", bot, "Report number %d is ready", 3)
	env.scan()
	_, row := env.row(groups.Patterned)
	batch, _ := env.st.NewBatch(1, "x", "", false, store.ToArchive)
	if err := env.st.LogPending(batch, 1, "Archive", row.Msgs); err != nil {
		t.Fatal(err)
	}
	session, err := mailbox.Open(mailbox.Config{Host: "127.0.0.1", Port: env.srv.Port, Security: "insecure", Username: "work", Password: demo.Password})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if _, err := session.ArchiveFolder(""); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Folder(mailbox.Inbox, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := session.Transfer([]uint32{row.Msgs[0].UID, row.Msgs[1].UID}, "Archive"); err != nil {
		t.Fatal(err)
	}
	env.scan()
	if count, miss, err := env.undo(batch); count != 2 || miss != 0 || err != nil {
		t.Fatal(count, miss, err)
	}
	env.count("work", "INBOX", 3)
}

// A failed copy must leave every mail in the inbox.
func TestFailedCopyLosesNothing(t *testing.T) {
	for _, capability := range []imap.Cap{imap.CapMove, imap.CapUIDPlus} {
		env := setup(t, capability)
		env.send("work", bot, "Report number %d is ready", 3)
		session, err := mailbox.Open(mailbox.Config{Host: "127.0.0.1", Port: env.srv.Port, Security: "insecure", Username: "work", Password: demo.Password})
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		box, err := session.Folder(mailbox.Inbox, false)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := session.Transfer(box.UIDs, "Missing folder"); err == nil {
			t.Fatal("expected an error")
		}
		env.count("work", "INBOX", 3)
	}
}

func TestDemoSet(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	if err := demo.Fill(env.srv); err != nil {
		t.Fatal(err)
	}
	for i, address := range []string{"work@demo", "private@demo"} {
		if err := env.st.AddAccount(&store.Account{Name: address, Kind: []string{"work", "private"}[i], Host: "127.0.0.1", Port: env.srv.Port, Security: "tls", Username: address}); err != nil {
			t.Fatal(err)
		}
	}
	env.scan()
	state, _ := env.a.State()
	decisions, covered := 0, 0
	for _, row := range state.Rows {
		t.Logf("%d %5d %-40s %s %v", row.Group, len(row.Msgs), row.Sender, row.Pattern, row.Reasons)
		if row.Group == groups.Patterned {
			decisions++
			covered += len(row.Msgs)
		}
	}
	t.Logf("%d decisions cover %d of %d", decisions, covered, state.Total)
	if decisions > 15 || covered*10 < state.Total*9 {
		t.Error("the grouping is too weak")
	}
}

func TestClient(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", bot, "Report number %d is ready", 3)
	env.send("private", "Anna <anna@y.example>", "Hello %d", 1)
	env.send("work", "PayPal <x@paypa1.com>", "Hello %d", 1)
	env.scan()
	list := func(filter search.Filter, want int) []*core.Item {
		t.Helper()
		filter.Limit = 100
		found, err := env.a.List(filter)
		if err != nil || found.Total != want || len(found.Items) != want {
			t.Fatal(found, err)
		}
		return found.Items
	}
	all := list(search.Filter{}, 5)
	list(search.Filter{Query: "REPORT ready"}, 3)
	list(search.Filter{Account: 2}, 1)
	item := list(search.Filter{Group: groups.People}, 1)[0]
	if _, body, err := env.a.Read(item.ID); err != nil || body.Text == "" {
		t.Fatal(body, err)
	}
	list(search.Filter{Unread: true}, 5) // reading alone changes nothing
	for _, seen := range []bool{true, false} {
		if err := env.a.SetFlag([]int64{item.ID}, seen, true); err != nil {
			t.Fatal(err)
		}
	}
	env.scan() // the server agrees with the local state
	list(search.Filter{Unread: true}, 4)
	list(search.Filter{Starred: true}, 1)
	var ids []int64
	for _, oneItem := range all {
		ids = append(ids, oneItem.ID)
	}
	// The starred and the suspicious mail stay.
	if result, err := env.move("archive", ids); err != nil || result.Archived != 3 || result.Skipped != 2 {
		t.Fatal(result, err)
	}
	list(search.Filter{}, 2)
}

// An unchanged scan must not make the list on screen stale.
func TestQuietScanKeepsRevision(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", bot, "Report number %d is ready", 3)
	env.scan()
	state, row := env.row(groups.Patterned)
	env.scan()
	if _, err := env.a.Decide(moves.Request{Rev: state.Rev, Key: row.Key, Account: 1, Action: "once", Seen: 0}); err != nil {
		t.Fatal(err)
	}
}

func TestSpamFolder(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	anna := "Anna <anna@y.example>"
	env.send("work", anna, "Hello %d", 1)
	// The spam flag alone does not make a frequent sender suspicious.
	for i := range 6 {
		mail := demo.Mail{From: bot, Subject: fmt.Sprintf("Report number %d is ready", i)}
		if i == 0 {
			mail.Extra = "X-Spam-Flag: YES\r\n"
		}
		if err := env.srv.Deliver("work", mail); err != nil {
			t.Fatal(err)
		}
	}
	for _, mail := range []demo.Mail{
		{From: anna, Subject: "Photos"},
		{From: anna, Subject: "Fake", Extra: "Authentication-Results: mx; dmarc=fail\r\n"},
		{From: "Win <win@prize.example>", Subject: "Prize"},
		{From: "New <new@new.example>", Subject: "New", Extra: "X-Spam-Flag: YES\r\n", Folder: "INBOX"},
	} {
		if mail.Folder == "" {
			mail.Folder = "Spam"
		}
		if err := env.srv.Deliver("work", mail); err != nil {
			t.Fatal(err)
		}
	}
	env.scan()
	if _, row := env.row(groups.Suspicious); row.Sender != "new@new.example" {
		t.Fatal(row)
	}
	if _, row := env.row(groups.Patterned); row.Counts[1] != 6 {
		t.Fatal(row.Counts)
	}
	inbox, _ := env.a.List(search.Filter{Limit: 50})
	spam, _ := env.a.List(search.Filter{Limit: 50, Group: groups.Spam})
	if inbox.Total != 8 || spam.Total != 3 {
		t.Fatal(inbox.Total, spam.Total)
	}
	state, _ := env.a.State()
	for _, row := range state.Rows {
		if row.Good { // one of the two mails from Anna is a fake
			t.Fatal(row)
		}
	}
	for _, item := range spam.Items {
		if item.Subject != "Photos" {
			continue
		}
		if _, body, err := env.a.Read(item.ID); err != nil || body.Text == "" {
			t.Fatal(body, err)
		}
		if _, err := env.move("archive", []int64{item.ID}); err == nil {
			t.Fatal("spam must not go to the archive")
		}
		if result, err := env.move("toinbox", []int64{item.ID}); err != nil || result.Restored != 1 || len(result.Errors) > 0 {
			t.Fatal(result, err)
		}
	}
	env.count("work", "INBOX", 9)
	env.count("work", "Spam", 2)
}

// Some servers use more than one spam folder, or an unknown name.
func TestFolderChoice(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	for _, folder := range []string{"Spam", "Spamverdacht", "Kein Spam"} {
		if err := env.srv.Deliver("work", demo.Mail{Folder: folder, From: "x@z.example", Subject: folder}); err != nil {
			t.Fatal(err)
		}
	}
	spam := func(want int) {
		t.Helper()
		env.scan()
		if found, _ := env.a.List(search.Filter{Group: groups.Spam, Limit: 9}); found.Total != want {
			t.Fatalf("%d spam mails, want %d", found.Total, want)
		}
	}
	spam(2)
	folders, err := env.a.Folders(1)
	if err != nil || len(folders.All) != 6 || len(folders.Spam) != 2 {
		t.Fatal(folders, err)
	}
	if err := env.a.SetFolders(Folders{ID: 1, Archive: "Kein Spam", Spam: []string{"Spam"}}); err != nil {
		t.Fatal(err)
	}
	spam(1)
	env.send("work", bot, "Report number %d is ready", 3)
	env.scan()
	env.decide(groups.Patterned, 1, "once")
	env.count("work", "Kein Spam", 4)
	if err := env.a.SetFolders(Folders{ID: 1, Archive: "Spam", Spam: []string{"Spam"}}); err == nil {
		t.Fatal("one folder can not be both")
	}
	if err := env.a.SetFolders(Folders{ID: 1}); err != nil {
		t.Fatal(err)
	}
	spam(0)
}

func TestEditBuiltins(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	set := func(name string, builtin classify.Builtin) {
		t.Helper()
		if err := env.a.SetBuiltin(name, builtin); err != nil {
			t.Fatal(err)
		}
	}
	env.send("work", bot, "Report number %d is ready", 4)
	env.scan()
	env.decide(groups.Patterned, 1, "keep")
	// An added sender is protected, also when a rule exists.
	if err := env.st.SetRule(store.Rule{Account: 1, Sender: "bot@x.example", Pattern: "report number * is ready", Action: "archive"}); err != nil {
		t.Fatal(err)
	}
	set("Bank", classify.Builtin{Also: []string{"x.example"}})
	if result := env.scan(); result.Archived != 0 {
		t.Fatal(result)
	}
	if _, row := env.row(groups.Protected); row.Counts[1] != 4 {
		t.Fatal(row.Counts)
	}
	if err := env.a.ResetBuiltin("Bank"); err != nil {
		t.Fatal(err)
	}
	if err := env.srv.Deliver("work", demo.Mail{From: bot, Subject: "Report number 9 is ready", Flagged: true}); err != nil {
		t.Fatal(err)
	}
	if result := env.scan(); result.Archived != 4 {
		t.Fatal(result)
	}
	set("Starred", classify.Builtin{Off: true})
	if result := env.scan(); result.Archived != 1 {
		t.Fatal(result)
	}
	if err := env.a.ResetBuiltin(""); err != nil {
		t.Fatal(err)
	}
	state, _ := env.a.State()
	for _, rule := range state.Builtins {
		if rule.Default == (rule.Name == "Starred") { // a switch in Settings, so it stays
			t.Fatal(rule)
		}
	}
}

// A page that reloads joins the running scan and gets its result.
func TestScanJoin(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	run := &scanRun{done: make(chan struct{})}
	env.a.scanMu.Lock()
	env.a.running = run
	env.a.scanMu.Unlock()
	got := make(chan *core.Result)
	go func() { result, _ := env.a.Scan(); got <- result }()
	select {
	case <-got:
		t.Fatal("did not wait for the running scan")
	case <-time.After(50 * time.Millisecond):
	}
	run.res = &core.Result{New: 7}
	env.a.scanMu.Lock()
	env.a.running = nil
	env.a.scanMu.Unlock()
	close(run.done)
	if result := <-got; result == nil || result.New != 7 {
		t.Fatal(result)
	}
	env.a.Working.Lock()
	if _, err := env.a.Scan(); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	env.a.Working.Unlock()
	env.scan()
	if env.a.running != nil {
		t.Fatal("still running")
	}
}

// A long scan must not block a new account.
func TestAddAccountDuringScan(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	if err := env.srv.AddUser("new"); err != nil {
		t.Fatal(err)
	}
	env.a.Working.Lock()
	defer env.a.Working.Unlock()
	done := make(chan error, 1)
	go func() {
		_, err := env.a.AddAccount(store.Account{Kind: "work", Host: "localhost", Port: env.srv.Port, Security: "tls", Username: "new", SMTPHost: "127.0.0.1", SMTPPort: 1, SMTPSecurity: "tls"}, demo.Password)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("blocked by the scan")
	}
}

func TestTidyRules(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	for _, rule := range []store.Rule{
		{Account: 1, Pattern: "* replied to your comment in ?", Action: "archive"},
		{Account: 1, Pattern: "? replied to your comment in r/a", Action: "archive"},
		{Account: 1, Pattern: "? replied to your comment in r/b", Action: "keep"},
		{Account: 2, Pattern: "? replied to your comment in r/c", Action: "archive"},
	} {
		rule.Sender = "bot@x.example"
		if err := env.st.SetRule(rule); err != nil {
			t.Fatal(err)
		}
	}
	if err := env.srv.Deliver("work", demo.Mail{From: bot, Subject: "u/dave replied to your comment in r/news"}); err != nil {
		t.Fatal(err)
	}
	if result := env.scan(); result.Archived != 1 {
		t.Fatal(result)
	}
	if rules, _ := env.st.Rules(); len(rules) != 3 {
		t.Fatal(rules)
	}
}

func TestSort(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	for _, pair := range [][2]string{{"Żaneta <z@x.example>", "b"}, {"anna <a@x.example>", "Re: C"}, {"Bob <b@x.example>", "a"}} {
		if err := env.srv.Deliver("work", demo.Mail{From: pair[0], Subject: pair[1]}); err != nil {
			t.Fatal(err)
		}
	}
	env.scan()
	names := func(filter search.Filter) (out []string) {
		filter.Limit = 2 // the order must be right before the page is cut
		found, err := env.a.List(filter)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range found.Items {
			out = append(out, strings.ToLower(item.Addr[:1]))
		}
		return
	}
	for want, filter := range map[string]search.Filter{"ab": {Sort: "from", Asc: true}, "zb": {Sort: "from"}, "bz": {Sort: "subject", Asc: true}, "az": {Sort: "subject"}} {
		if got := strings.Join(names(filter), ""); got != want {
			t.Errorf("%+v: %s, want %s", filter, got, want)
		}
	}
	upwards, down := names(search.Filter{Sort: "date", Asc: true}), names(search.Filter{})
	if upwards[0] == down[0] {
		t.Error("date order", upwards, down)
	}
}

func TestPrefs(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	if err := env.a.SetPref("intro", "1"); err != nil {
		t.Fatal(err)
	}
	if state, err := env.a.State(); err != nil || state.Prefs["intro"] != "1" {
		t.Fatal(state, err)
	}
	if env.a.SetPref("other", "1") == nil || env.a.SetPref("sorts", strings.Repeat("x", 3000)) == nil {
		t.Fatal("must fail")
	}
}

// Mail that the provider sorts into folders is part of the inbox. The first
// mail of each folder has UID 1, so the folders must not mix.
func TestFiledFolders(t *testing.T) {
	for name, caps := range map[string][]imap.Cap{"move": {imap.CapMove, imap.CapUIDPlus}, "copy": {imap.CapUIDPlus}} {
		t.Run(name, func(t *testing.T) {
			env := setup(t, caps...)
			for _, folder := range []string{"KSIĄŻKI", "Teczka", "Teczka/Zakupy", "Archive", "Archive/2019", "Sent Items", "Templates"} {
				if err := env.srv.AddFolder("work", folder); err != nil {
					t.Fatal(err)
				}
				for i := range 4 {
					if err := env.srv.Deliver("work", demo.Mail{Folder: folder, From: bot, Subject: fmt.Sprintf("Report number %d is ready", i)}); err != nil {
						t.Fatal(err)
					}
				}
			}
			env.send("work", bot, "Report number %d is ready", 4)
			env.scan()
			list := func(query string, want int) []*core.Item {
				t.Helper()
				found, err := env.a.List(search.Filter{Query: query, Limit: 100})
				if err != nil || found.Total != want {
					t.Fatal(query, found, err)
				}
				return found.Items
			}
			state := func(inbox, ksiazki, zakupy, archive int) {
				t.Helper()
				env.count("work", "INBOX", inbox)
				env.count("work", "KSIĄŻKI", ksiazki)
				env.count("work", "Teczka/Zakupy", zakupy)
				env.count("work", "Archive", archive)
			}
			undo := func(want int) {
				t.Helper()
				batches, _ := env.st.Batches()
				if count, miss, err := env.undo(batches[0].ID); count != want || miss != 0 || err != nil {
					t.Fatal(count, miss, err)
				}
			}
			list("", 16)
			list("ksiazki", 4)
			list("TECZKA", 8)
			item := list("książki report", 4)[0]
			if found, err := env.a.List(search.Filter{Account: 1, Folder: "Teczka/Zakupy", Limit: 9}); err != nil || found.Total != 4 || found.Items[0].Folder != "Teczka/Zakupy" {
				t.Fatal(found, err)
			}
			local := []string{}
			accounts, _ := env.st.Accounts()
			for _, folder := range accounts[0].Folders {
				if folder.Local {
					local = append(local, folder.Name)
				}
			}
			if len(local) != 4 { // also "Kein Spam", which is a normal folder
				t.Fatal(local)
			}
			if _, body, err := env.a.Read(item.ID); err != nil || body.Text == "" {
				t.Fatal(err)
			}
			if err := env.a.SetFlag([]int64{item.ID}, true, true); err != nil {
				t.Fatal(err)
			}
			env.scan()
			if found, _ := env.a.List(search.Filter{Unread: true, Limit: 1}); found.Total != 15 {
				t.Fatal(found.Total)
			}
			// A click on selected mails takes them from every folder, and undo returns each to its own.
			var ids []int64
			for _, oneItem := range list("", 16) {
				ids = append(ids, oneItem.ID)
			}
			if result, err := env.move("delete", ids); err != nil || result.Deleted != 16 || len(result.Errors) > 0 {
				t.Fatal(result, err)
			}
			state(0, 0, 0, 4)
			undo(16)
			state(4, 4, 4, 4)
			// A rule takes all folders, except where the user switched it off.
			folders, err := env.a.Folders(1)
			if err != nil || len(folders.RulesOff) != 0 {
				t.Fatal(folders, err)
			}
			folders.Archive, folders.RulesOff = "Archive", []string{"KSIĄŻKI"}
			if err := env.a.SetFolders(*folders); err != nil {
				t.Fatal(err)
			}
			if result := env.decide(groups.Patterned, 1, "always"); result.Archived != 12 || result.Held != 4 {
				t.Fatal(result)
			}
			state(0, 4, 0, 16)
			if err := env.srv.Deliver("work", demo.Mail{Folder: "KSIĄŻKI", From: bot, Subject: "Report number 77 is ready"}); err != nil {
				t.Fatal(err)
			}
			if err := env.srv.Deliver("work", demo.Mail{Folder: "Teczka/Zakupy", From: bot, Subject: "Report number 78 is ready"}); err != nil {
				t.Fatal(err)
			}
			env.send("work", bot, "Report number 7%d is ready", 1)
			if result := env.scan(); result.Archived != 2 || result.New != 3 {
				t.Fatal(result)
			}
			state(0, 5, 0, 18)
			if result := env.decide(groups.Patterned, 1, "once"); result.Archived != 5 {
				t.Fatal(result)
			}
			undo(5)
			state(0, 5, 0, 18)
		})
	}
}

// A crash during a move from a folder is settled for that folder only.
func TestCrashInFolder(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.srv.AddFolder("work", "KSIAZKI")
	env.srv.AddFolder("work", "Archive")
	env.send("work", bot, "Report number %d is ready", 3)
	for i := range 3 {
		env.srv.Deliver("work", demo.Mail{Folder: "KSIAZKI", From: bot, Subject: fmt.Sprintf("Report number 9%d is ready", i)})
	}
	env.scan()
	var msgs []*classify.Msg
	all, _ := env.st.Messages(store.Inbox)
	for _, msg := range all {
		if msg.Folder == "KSIAZKI" {
			msgs = append(msgs, msg)
		}
	}
	batch, _ := env.st.NewBatch(1, "x", "", false, store.ToArchive)
	if err := env.st.LogPending(batch, 1, "Archive", msgs); err != nil {
		t.Fatal(err)
	}
	session, err := mailbox.Open(mailbox.Config{Host: "127.0.0.1", Port: env.srv.Port, Security: "insecure", Username: "work", Password: demo.Password})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if _, err := session.Folder("KSIAZKI", false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := session.Transfer([]uint32{msgs[0].UID, msgs[1].UID}, "Archive"); err != nil {
		t.Fatal(err)
	}
	env.scan()
	if all, _ = env.st.Messages(store.Inbox); len(all) != 4 {
		t.Fatal(len(all))
	}
	if count, miss, err := env.undo(batch); count != 2 || miss != 0 || err != nil {
		t.Fatal(count, miss, err)
	}
	env.count("work", "KSIAZKI", 3)
	env.count("work", "INBOX", 3)
}

// A pattern moves to a group alone. No rule archives it there.
func TestPatternGroup(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", "Bot <bot@x.example>", "Report number %d is ready", 5)
	env.send("work", "Bot <bot@x.example>", "Backup %d finished today", 5)
	env.scan()
	find := func(pat string) *groups.Row {
		t.Helper()
		state, err := env.a.State()
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range state.Rows {
			if row.Pattern == pat {
				return row
			}
		}
		return nil
	}
	const report, backup = "report number * is ready", "backup * finished today"
	if find(report) == nil || find(backup) == nil {
		t.Fatal("no patterns")
	}
	set := func(to string) {
		t.Helper()
		if err := env.a.SetPatternGroup("bot@x.example", report, to); err != nil {
			t.Fatal(err)
		}
	}
	// It replaces an archive rule, and a wider archive rule does not reach it.
	if err := env.st.SetRule(store.Rule{Account: 1, Sender: "bot@x.example", Pattern: report, Action: "archive"}); err != nil {
		t.Fatal(err)
	}
	set("Bank")
	if err := env.st.SetRule(store.Rule{Sender: "bot@x.example", Pattern: "**", Action: "archive"}); err != nil {
		t.Fatal(err)
	}
	if row := find(report); row.Group != groups.Protected || len(row.Msgs) != 5 || !slices.Equal(row.Reasons, []string{"Bank"}) {
		t.Fatal(row)
	}
	if result := env.scan(); result.Archived != 5 {
		t.Fatal(result)
	}
	env.count("work", "INBOX", 5)
	env.send("work", "Bot <bot@x.example>", "Report number 9%d is ready", 1)
	if result := env.scan(); result.Archived != 0 || len(find(report).Msgs) != 6 {
		t.Fatal(result)
	}
	set("People")
	if row := find(report); row.Group != groups.People {
		t.Fatal(row)
	}
	// A group that is off in Rules takes no mail.
	for _, to := range []string{"Suspicious", "Starred", "x"} {
		if err := env.a.SetPatternGroup("bot@x.example", report, to); err == nil {
			t.Fatal(to)
		}
	}
	rules, _ := env.st.Rules()
	for _, rule := range rules {
		if rule.Pattern == "**" {
			if err := env.a.DeleteRule(rule.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	set("Patterns")
	if row := find(report); row.Group != groups.Patterned || len(row.Decisions) != 0 {
		t.Fatal(row)
	}
}
