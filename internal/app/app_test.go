package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

type secrets struct{}

func (secrets) Get(string) (string, error) { return demo.Password, nil }
func (secrets) Set(string, string) error   { return nil }
func (secrets) Delete(string) error        { return nil }

type env struct {
	t   *testing.T
	a   *App
	st  *store.Store
	srv *demo.Server
}

func setup(t *testing.T, caps ...imap.Cap) *env {
	t.Helper()
	srv, err := demo.Start(caps...)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close(); srv.Close() })
	e := &env{t, New(st, secrets{}, true), st, srv}
	for _, k := range []string{"work", "private"} {
		if err := srv.AddUser(k); err != nil {
			t.Fatal(err)
		}
		if err := st.AddAccount(&store.Account{Name: k, Kind: k, Host: "127.0.0.1", Port: srv.Port, Security: "tls", Username: k}); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func (e *env) send(user, from, subj string, n int) {
	e.t.Helper()
	for i := range n {
		if err := e.srv.Deliver(user, demo.Mail{From: from, Subject: fmt.Sprintf(subj, i)}); err != nil {
			e.t.Fatal(err)
		}
	}
}

func (e *env) scan() *Result {
	e.t.Helper()
	r, err := e.a.Scan()
	if err != nil || len(r.Errors) > 0 {
		e.t.Fatal(r, err)
	}
	return r
}

func (e *env) row(group int) (*State, *Row) {
	e.t.Helper()
	s, err := e.a.State()
	if err != nil {
		e.t.Fatal(err)
	}
	for _, r := range s.Rows {
		if r.Group == group {
			return s, r
		}
	}
	e.t.Fatalf("no row in group %d", group)
	return nil, nil
}

func (e *env) decide(group int, account int64, action string) *Result {
	e.t.Helper()
	s, r := e.row(group)
	res, err := e.a.Decide(Request{s.Rev, r.Key, account, action})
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
			e := setup(t, caps...)
			e.send("work", bot, "Report number %d is ready", 5)
			e.send("private", bot, "Report number %d is ready", 4)
			e.scan()
			// One row covers both accounts, but the decision covers one.
			if _, r := e.row(Patterned); r.Counts[1] != 5 || r.Counts[2] != 4 {
				t.Fatal(r.Counts)
			}
			if r := e.decide(Patterned, 1, "always"); r.Archived != 5 {
				t.Fatal(r)
			}
			e.count("work", "INBOX", 0)
			e.count("work", "Archive", 5)
			e.count("private", "INBOX", 4)

			e.send("work", bot, "Report number %d is ready", 1)
			e.send("work", bot, "Report number %d has failed", 1)
			if r := e.scan(); r.Archived != 1 {
				t.Fatal(r)
			}
			e.count("work", "INBOX", 1)

			s, _ := e.a.State()
			for _, b := range s.Batches {
				if _, miss, err := e.a.Undo(b.ID); err != nil || miss != 0 {
					t.Fatal(miss, err)
				}
			}
			e.count("work", "INBOX", 7)
			e.count("work", "Archive", 0)
			// The rule must not move mail that the user put back.
			if r := e.scan(); r.Archived != 0 {
				t.Fatal(r)
			}
		})
	}
}

func TestNoSafeMove(t *testing.T) {
	e := setup(t)
	e.send("work", bot, "Report number %d is ready", 3)
	e.scan()
	s, r := e.row(Patterned)
	res, err := e.a.Decide(Request{s.Rev, r.Key, 1, "once"})
	if err != nil || len(res.Errors) != 1 || res.Archived != 0 {
		t.Fatal(res, err)
	}
	e.count("work", "INBOX", 3)
	if _, err := e.a.AddAccount(store.Account{Kind: "work", Host: "localhost", Port: e.srv.Port, Security: "tls", Username: "work"}, demo.Password); !errors.Is(err, mailbox.ErrUnsafe) {
		t.Fatal(err)
	}
}

func TestNeverAutomatic(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.send("work", bot, "Report number %d is ready", 3)
	e.scan()
	e.decide(Patterned, 0, "always")
	// Same sender and pattern, but starred, without an ID, or with a failed check.
	for _, m := range []demo.Mail{
		{From: bot, Subject: "Report number 9 is ready", Flagged: true},
		{From: bot, Subject: "Report number 9 is ready", NoID: true},
		{From: bot, Subject: "Report number 9 is ready", Extra: "Authentication-Results: mx; dmarc=fail\r\n"},
	} {
		if err := e.srv.Deliver("work", m); err != nil {
			t.Fatal(err)
		}
	}
	e.send("work", "GitHub <noreply@github.com>", "Your login code is 12345%d", 5)
	e.send("work", "Anna <anna@y.example>", "Report number %d is ready", 5)
	// Even a stored rule must not move protected mail.
	if err := e.st.SetRule(store.Rule{Sender: "noreply@github.com", Pattern: "your login code is *", Action: "archive"}); err != nil {
		t.Fatal(err)
	}
	if r := e.scan(); r.Archived != 0 {
		t.Fatal(r)
	}
	e.count("work", "INBOX", 13)
	// The page tells why. The group has only what the user puts there.
	s, r := e.row(Patterned)
	for _, x := range s.Rows {
		if x.Group == Protected {
			t.Fatal("a guess is in the group", x.Sender)
		}
		if x.Sender == "noreply@github.com" {
			r = x
		}
	}
	if r.Locked != 5 || !slices.Equal(r.Locks, []string{"Security"}) || len(r.LockedBy) == 0 {
		t.Fatal(r.Locked, r.Locks, r.LockedBy)
	}
	// A click on the row does not unlock login codes.
	if res, err := e.a.Decide(Request{s.Rev, r.Key, 1, "always"}); err != nil || res.Archived != 0 || res.Locked != 5 {
		t.Fatal(res, err)
	}
	e.count("work", "INBOX", 13)
	if err := e.a.SetGroup("noreply@github.com", "Security"); err != nil {
		t.Fatal(err)
	}
	s, r = e.row(Protected)
	if _, err := e.a.Decide(Request{s.Rev, r.Key, 1, "always"}); err == nil {
		t.Fatal("protected mail must not accept a rule")
	}
	s, r = e.row(Suspicious)
	if _, err := e.a.Decide(Request{s.Rev, r.Key, 1, "once"}); err == nil {
		t.Fatal("suspicious mail must not move")
	}
	if _, err := e.a.Decide(Request{s.Rev - 1, r.Key, 1, "checked"}); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
}

// A crash after the move leaves a pending entry. The next scan settles it.
func TestCrashAfterMove(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.send("work", bot, "Report number %d is ready", 3)
	e.scan()
	_, r := e.row(Patterned)
	b, _ := e.st.NewBatch(1, "x", "", false, store.ToArchive)
	if err := e.st.LogPending(b, 1, "Archive", r.msgs); err != nil {
		t.Fatal(err)
	}
	s, err := mailbox.Open(mailbox.Config{Host: "127.0.0.1", Port: e.srv.Port, Security: "insecure", Username: "work", Password: demo.Password})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.ArchiveFolder(""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Inbox(false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Transfer([]uint32{r.msgs[0].UID, r.msgs[1].UID}, "Archive"); err != nil {
		t.Fatal(err)
	}
	e.scan()
	if n, miss, err := e.a.Undo(b); n != 2 || miss != 0 || err != nil {
		t.Fatal(n, miss, err)
	}
	e.count("work", "INBOX", 3)
}

// A failed copy must leave every mail in the inbox.
func TestFailedCopyLosesNothing(t *testing.T) {
	for _, c := range []imap.Cap{imap.CapMove, imap.CapUIDPlus} {
		e := setup(t, c)
		e.send("work", bot, "Report number %d is ready", 3)
		s, err := mailbox.Open(mailbox.Config{Host: "127.0.0.1", Port: e.srv.Port, Security: "insecure", Username: "work", Password: demo.Password})
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		box, err := s.Inbox(false)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := s.Transfer(box.UIDs, "Missing folder"); err == nil {
			t.Fatal("expected an error")
		}
		e.count("work", "INBOX", 3)
	}
}

func TestDemoSet(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	if err := demo.Fill(e.srv); err != nil {
		t.Fatal(err)
	}
	for i, u := range []string{"work@demo", "private@demo"} {
		if err := e.st.AddAccount(&store.Account{Name: u, Kind: []string{"work", "private"}[i], Host: "127.0.0.1", Port: e.srv.Port, Security: "tls", Username: u}); err != nil {
			t.Fatal(err)
		}
	}
	e.scan()
	s, _ := e.a.State()
	decisions, covered := 0, 0
	for _, r := range s.Rows {
		t.Logf("%d %5d %-40s %s %v", r.Group, len(r.msgs), r.Sender, r.Pattern, r.Reasons)
		if r.Group == Patterned {
			decisions++
			covered += len(r.msgs)
		}
	}
	t.Logf("%d decisions cover %d of %d", decisions, covered, s.Total)
	if decisions > 15 || covered*10 < s.Total*9 {
		t.Error("the grouping is too weak")
	}
}

func TestClient(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.send("work", bot, "Report number %d is ready", 3)
	e.send("private", "Anna <anna@y.example>", "Hello %d", 1)
	e.send("work", "PayPal <x@paypa1.com>", "Hello %d", 1)
	e.scan()
	list := func(f Filter, want int) []*Item {
		t.Helper()
		f.Limit = 100
		p, err := e.a.List(f)
		if err != nil || p.Total != want || len(p.Items) != want {
			t.Fatal(p, err)
		}
		return p.Items
	}
	all := list(Filter{}, 5)
	list(Filter{Query: "REPORT ready"}, 3)
	list(Filter{Account: 2}, 1)
	it := list(Filter{Group: People}, 1)[0]
	if _, b, err := e.a.Read(it.ID); err != nil || b.Text == "" {
		t.Fatal(b, err)
	}
	list(Filter{Unread: true}, 5) // reading alone changes nothing
	for _, seen := range []bool{true, false} {
		if err := e.a.SetFlag([]int64{it.ID}, seen, true); err != nil {
			t.Fatal(err)
		}
	}
	e.scan() // the server agrees with the local state
	list(Filter{Unread: true}, 4)
	list(Filter{Starred: true}, 1)
	var ids []int64
	for _, m := range all {
		ids = append(ids, m.ID)
	}
	// The starred and the suspicious mail stay.
	if r, err := e.a.ArchiveMails(ids); err != nil || r.Archived != 3 || r.Skipped != 2 {
		t.Fatal(r, err)
	}
	list(Filter{}, 2)
}

// An unchanged scan must not make the list on screen stale.
func TestQuietScanKeepsRevision(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.send("work", bot, "Report number %d is ready", 3)
	e.scan()
	s, r := e.row(Patterned)
	e.scan()
	if _, err := e.a.Decide(Request{s.Rev, r.Key, 1, "once"}); err != nil {
		t.Fatal(err)
	}
}

func TestSpamFolder(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	anna := "Anna <anna@y.example>"
	e.send("work", anna, "Hello %d", 1)
	// The spam flag alone does not make a frequent sender suspicious.
	for i := range 6 {
		m := demo.Mail{From: bot, Subject: fmt.Sprintf("Report number %d is ready", i)}
		if i == 0 {
			m.Extra = "X-Spam-Flag: YES\r\n"
		}
		if err := e.srv.Deliver("work", m); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range []demo.Mail{
		{From: anna, Subject: "Photos"},
		{From: anna, Subject: "Fake", Extra: "Authentication-Results: mx; dmarc=fail\r\n"},
		{From: "Win <win@prize.example>", Subject: "Prize"},
		{From: "New <new@new.example>", Subject: "New", Extra: "X-Spam-Flag: YES\r\n", Folder: "INBOX"},
	} {
		if m.Folder == "" {
			m.Folder = "Spam"
		}
		if err := e.srv.Deliver("work", m); err != nil {
			t.Fatal(err)
		}
	}
	e.scan()
	if _, r := e.row(Suspicious); r.Sender != "new@new.example" {
		t.Fatal(r)
	}
	if _, r := e.row(Patterned); r.Counts[1] != 6 {
		t.Fatal(r.Counts)
	}
	inbox, _ := e.a.List(Filter{Limit: 50})
	spam, _ := e.a.List(Filter{Limit: 50, Group: Spam})
	if inbox.Total != 8 || spam.Total != 3 {
		t.Fatal(inbox.Total, spam.Total)
	}
	s, _ := e.a.State()
	for _, r := range s.Rows {
		if r.Good { // one of the two mails from Anna is a fake
			t.Fatal(r)
		}
	}
	for _, it := range spam.Items {
		if it.Subject != "Photos" {
			continue
		}
		if _, b, err := e.a.Read(it.ID); err != nil || b.Text == "" {
			t.Fatal(b, err)
		}
		if _, err := e.a.ArchiveMails([]int64{it.ID}); err == nil {
			t.Fatal("spam must not go to the archive")
		}
		if r, err := e.a.ToInbox([]int64{it.ID}); err != nil || r.Restored != 1 || len(r.Errors) > 0 {
			t.Fatal(r, err)
		}
	}
	e.count("work", "INBOX", 9)
	e.count("work", "Spam", 2)
}

// Some servers use more than one spam folder, or an unknown name.
func TestFolderChoice(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	for _, f := range []string{"Spam", "Spamverdacht", "Kein Spam"} {
		if err := e.srv.Deliver("work", demo.Mail{Folder: f, From: "x@z.example", Subject: f}); err != nil {
			t.Fatal(err)
		}
	}
	spam := func(want int) {
		t.Helper()
		e.scan()
		if p, _ := e.a.List(Filter{Group: Spam, Limit: 9}); p.Total != want {
			t.Fatalf("%d spam mails, want %d", p.Total, want)
		}
	}
	spam(2)
	f, err := e.a.Folders(1)
	if err != nil || len(f.All) != 6 || len(f.Spam) != 2 {
		t.Fatal(f, err)
	}
	if err := e.a.SetFolders(Folders{ID: 1, Archive: "Kein Spam", Spam: []string{"Spam"}}); err != nil {
		t.Fatal(err)
	}
	spam(1)
	e.send("work", bot, "Report number %d is ready", 3)
	e.scan()
	e.decide(Patterned, 1, "once")
	e.count("work", "Kein Spam", 4)
	if err := e.a.SetFolders(Folders{ID: 1, Archive: "Spam", Spam: []string{"Spam"}}); err == nil {
		t.Fatal("one folder can not be both")
	}
	if err := e.a.SetFolders(Folders{ID: 1}); err != nil {
		t.Fatal(err)
	}
	spam(0)
}

func TestEditBuiltins(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	set := func(name string, b classify.Builtin) {
		t.Helper()
		if err := e.a.SetBuiltin(name, b); err != nil {
			t.Fatal(err)
		}
	}
	e.send("work", bot, "Report number %d is ready", 4)
	e.scan()
	e.decide(Patterned, 1, "keep")
	// An added sender is protected, also when a rule exists.
	if err := e.st.SetRule(store.Rule{Account: 1, Sender: "bot@x.example", Pattern: "report number * is ready", Action: "archive"}); err != nil {
		t.Fatal(err)
	}
	set("Bank", classify.Builtin{Also: []string{"x.example"}})
	if r := e.scan(); r.Archived != 0 {
		t.Fatal(r)
	}
	if _, r := e.row(Protected); r.Counts[1] != 4 {
		t.Fatal(r.Counts)
	}
	if err := e.a.ResetBuiltin("Bank"); err != nil {
		t.Fatal(err)
	}
	if err := e.srv.Deliver("work", demo.Mail{From: bot, Subject: "Report number 9 is ready", Flagged: true}); err != nil {
		t.Fatal(err)
	}
	if r := e.scan(); r.Archived != 4 {
		t.Fatal(r)
	}
	set("Starred", classify.Builtin{Off: true})
	if r := e.scan(); r.Archived != 1 {
		t.Fatal(r)
	}
	if err := e.a.ResetBuiltin(""); err != nil {
		t.Fatal(err)
	}
	s, _ := e.a.State()
	for _, b := range s.Builtins {
		if b.Default == (b.Name == "Starred") { // a switch in Settings, so it stays
			t.Fatal(b)
		}
	}
}

// A page that reloads joins the running scan and gets its result.
func TestScanJoin(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	run := &scanRun{done: make(chan struct{})}
	e.a.scanMu.Lock()
	e.a.running = run
	e.a.scanMu.Unlock()
	got := make(chan *Result)
	go func() { r, _ := e.a.Scan(); got <- r }()
	select {
	case <-got:
		t.Fatal("did not wait for the running scan")
	case <-time.After(50 * time.Millisecond):
	}
	run.res = &Result{New: 7}
	e.a.scanMu.Lock()
	e.a.running = nil
	e.a.scanMu.Unlock()
	close(run.done)
	if r := <-got; r == nil || r.New != 7 {
		t.Fatal(r)
	}
	e.a.op.Lock()
	if _, err := e.a.Scan(); err != ErrBusy {
		t.Fatal(err)
	}
	e.a.op.Unlock()
	e.scan()
	if e.a.running != nil {
		t.Fatal("still running")
	}
}

// A long scan must not block a new account.
func TestAddAccountDuringScan(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	if err := e.srv.AddUser("new"); err != nil {
		t.Fatal(err)
	}
	e.a.op.Lock()
	defer e.a.op.Unlock()
	done := make(chan error, 1)
	go func() {
		_, err := e.a.AddAccount(store.Account{Kind: "work", Host: "localhost", Port: e.srv.Port, Security: "tls", Username: "new", SMTPHost: "127.0.0.1", SMTPPort: 1, SMTPSecurity: "tls"}, demo.Password)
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
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	for _, r := range []store.Rule{
		{Account: 1, Pattern: "* replied to your comment in ?", Action: "archive"},
		{Account: 1, Pattern: "? replied to your comment in r/a", Action: "archive"},
		{Account: 1, Pattern: "? replied to your comment in r/b", Action: "keep"},
		{Account: 2, Pattern: "? replied to your comment in r/c", Action: "archive"},
	} {
		r.Sender = "bot@x.example"
		if err := e.st.SetRule(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.srv.Deliver("work", demo.Mail{From: bot, Subject: "u/dave replied to your comment in r/news"}); err != nil {
		t.Fatal(err)
	}
	if r := e.scan(); r.Archived != 1 {
		t.Fatal(r)
	}
	if rules, _ := e.st.Rules(); len(rules) != 3 {
		t.Fatal(rules)
	}
}

func TestSort(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	for _, m := range [][2]string{{"Żaneta <z@x.example>", "b"}, {"anna <a@x.example>", "Re: C"}, {"Bob <b@x.example>", "a"}} {
		if err := e.srv.Deliver("work", demo.Mail{From: m[0], Subject: m[1]}); err != nil {
			t.Fatal(err)
		}
	}
	e.scan()
	names := func(f Filter) (out []string) {
		f.Limit = 2 // the order must be right before the page is cut
		p, err := e.a.List(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range p.Items {
			out = append(out, strings.ToLower(it.Addr[:1]))
		}
		return
	}
	for want, f := range map[string]Filter{"ab": {Sort: "from", Asc: true}, "zb": {Sort: "from"}, "bz": {Sort: "subject", Asc: true}, "az": {Sort: "subject"}} {
		if got := strings.Join(names(f), ""); got != want {
			t.Errorf("%+v: %s, want %s", f, got, want)
		}
	}
	up, down := names(Filter{Sort: "date", Asc: true}), names(Filter{})
	if up[0] == down[0] {
		t.Error("date order", up, down)
	}
}

func TestPrefs(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	if err := e.a.SetPref("intro", "1"); err != nil {
		t.Fatal(err)
	}
	if s, err := e.a.State(); err != nil || s.Prefs["intro"] != "1" {
		t.Fatal(s, err)
	}
	if e.a.SetPref("other", "1") == nil || e.a.SetPref("sorts", strings.Repeat("x", 3000)) == nil {
		t.Fatal("must fail")
	}
}

// Mail that the provider sorts into folders is part of the inbox. The first
// mail of each folder has UID 1, so the folders must not mix.
func TestFiledFolders(t *testing.T) {
	for name, caps := range map[string][]imap.Cap{"move": {imap.CapMove, imap.CapUIDPlus}, "copy": {imap.CapUIDPlus}} {
		t.Run(name, func(t *testing.T) {
			e := setup(t, caps...)
			for _, f := range []string{"KSIĄŻKI", "Teczka", "Teczka/Zakupy", "Archive", "Archive/2019", "Sent Items", "Templates"} {
				if err := e.srv.AddFolder("work", f); err != nil {
					t.Fatal(err)
				}
				for i := range 4 {
					if err := e.srv.Deliver("work", demo.Mail{Folder: f, From: bot, Subject: fmt.Sprintf("Report number %d is ready", i)}); err != nil {
						t.Fatal(err)
					}
				}
			}
			e.send("work", bot, "Report number %d is ready", 4)
			e.scan()
			list := func(q string, want int) []*Item {
				t.Helper()
				p, err := e.a.List(Filter{Query: q, Limit: 100})
				if err != nil || p.Total != want {
					t.Fatal(q, p, err)
				}
				return p.Items
			}
			state := func(inbox, ksiazki, zakupy, archive int) {
				t.Helper()
				e.count("work", "INBOX", inbox)
				e.count("work", "KSIĄŻKI", ksiazki)
				e.count("work", "Teczka/Zakupy", zakupy)
				e.count("work", "Archive", archive)
			}
			undo := func(want int) {
				t.Helper()
				b, _ := e.st.Batches()
				if n, miss, err := e.a.Undo(b[0].ID); n != want || miss != 0 || err != nil {
					t.Fatal(n, miss, err)
				}
			}
			list("", 16)
			list("ksiazki", 4)
			list("TECZKA", 8)
			w := list("książki report", 4)[0]
			if p, err := e.a.List(Filter{Account: 1, Folder: "Teczka/Zakupy", Limit: 9}); err != nil || p.Total != 4 || p.Items[0].Folder != "Teczka/Zakupy" {
				t.Fatal(p, err)
			}
			local := []string{}
			ac, _ := e.st.Accounts()
			for _, f := range ac[0].Folders {
				if f.Local {
					local = append(local, f.Name)
				}
			}
			if len(local) != 4 { // also "Kein Spam", which is a normal folder
				t.Fatal(local)
			}
			if _, b, err := e.a.Read(w.ID); err != nil || b.Text == "" {
				t.Fatal(err)
			}
			if err := e.a.SetFlag([]int64{w.ID}, true, true); err != nil {
				t.Fatal(err)
			}
			e.scan()
			if p, _ := e.a.List(Filter{Unread: true, Limit: 1}); p.Total != 15 {
				t.Fatal(p.Total)
			}
			// A click on selected mails takes them from every folder, and undo returns each to its own.
			var ids []int64
			for _, it := range list("", 16) {
				ids = append(ids, it.ID)
			}
			if r, err := e.a.DeleteMails(ids); err != nil || r.Deleted != 16 || len(r.Errors) > 0 {
				t.Fatal(r, err)
			}
			state(0, 0, 0, 4)
			undo(16)
			state(4, 4, 4, 4)
			// A rule takes all folders, except where the user switched it off.
			f, err := e.a.Folders(1)
			if err != nil || len(f.RulesOff) != 0 {
				t.Fatal(f, err)
			}
			f.Archive, f.RulesOff = "Archive", []string{"KSIĄŻKI"}
			if err := e.a.SetFolders(*f); err != nil {
				t.Fatal(err)
			}
			if r := e.decide(Patterned, 1, "always"); r.Archived != 12 || r.Held != 4 {
				t.Fatal(r)
			}
			state(0, 4, 0, 16)
			if err := e.srv.Deliver("work", demo.Mail{Folder: "KSIĄŻKI", From: bot, Subject: "Report number 77 is ready"}); err != nil {
				t.Fatal(err)
			}
			if err := e.srv.Deliver("work", demo.Mail{Folder: "Teczka/Zakupy", From: bot, Subject: "Report number 78 is ready"}); err != nil {
				t.Fatal(err)
			}
			e.send("work", bot, "Report number 7%d is ready", 1)
			if r := e.scan(); r.Archived != 2 || r.New != 3 {
				t.Fatal(r)
			}
			state(0, 5, 0, 18)
			if r := e.decide(Patterned, 1, "once"); r.Archived != 5 {
				t.Fatal(r)
			}
			undo(5)
			state(0, 5, 0, 18)
		})
	}
}

// A crash during a move from a folder is settled for that folder only.
func TestCrashInFolder(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.srv.AddFolder("work", "KSIAZKI")
	e.srv.AddFolder("work", "Archive")
	e.send("work", bot, "Report number %d is ready", 3)
	for i := range 3 {
		e.srv.Deliver("work", demo.Mail{Folder: "KSIAZKI", From: bot, Subject: fmt.Sprintf("Report number 9%d is ready", i)})
	}
	e.scan()
	var ms []*classify.Msg
	all, _ := e.st.Messages(store.Inbox)
	for _, m := range all {
		if m.Folder == "KSIAZKI" {
			ms = append(ms, m)
		}
	}
	b, _ := e.st.NewBatch(1, "x", "", false, store.ToArchive)
	if err := e.st.LogPending(b, 1, "Archive", ms); err != nil {
		t.Fatal(err)
	}
	s, err := mailbox.Open(mailbox.Config{Host: "127.0.0.1", Port: e.srv.Port, Security: "insecure", Username: "work", Password: demo.Password})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Folder("KSIAZKI", false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Transfer([]uint32{ms[0].UID, ms[1].UID}, "Archive"); err != nil {
		t.Fatal(err)
	}
	e.scan()
	if all, _ = e.st.Messages(store.Inbox); len(all) != 4 {
		t.Fatal(len(all))
	}
	if n, miss, err := e.a.Undo(b); n != 2 || miss != 0 || err != nil {
		t.Fatal(n, miss, err)
	}
	e.count("work", "KSIAZKI", 3)
	e.count("work", "INBOX", 3)
}

// A pattern moves to a group alone. No rule archives it there.
func TestPatternGroup(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.send("work", "Bot <bot@x.example>", "Report number %d is ready", 5)
	e.send("work", "Bot <bot@x.example>", "Backup %d finished today", 5)
	e.scan()
	find := func(pat string) *Row {
		t.Helper()
		s, err := e.a.State()
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range s.Rows {
			if r.Pattern == pat {
				return r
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
		if err := e.a.SetPatternGroup("bot@x.example", report, to); err != nil {
			t.Fatal(err)
		}
	}
	// It replaces an archive rule, and a wider archive rule does not reach it.
	if err := e.st.SetRule(store.Rule{Account: 1, Sender: "bot@x.example", Pattern: report, Action: "archive"}); err != nil {
		t.Fatal(err)
	}
	set("Bank")
	if err := e.st.SetRule(store.Rule{Sender: "bot@x.example", Pattern: "**", Action: "archive"}); err != nil {
		t.Fatal(err)
	}
	if r := find(report); r.Group != Protected || len(r.msgs) != 5 || !slices.Equal(r.Reasons, []string{"Bank"}) {
		t.Fatal(r)
	}
	if r := e.scan(); r.Archived != 5 {
		t.Fatal(r)
	}
	e.count("work", "INBOX", 5)
	e.send("work", "Bot <bot@x.example>", "Report number 9%d is ready", 1)
	if r := e.scan(); r.Archived != 0 || len(find(report).msgs) != 6 {
		t.Fatal(r)
	}
	set("People")
	if r := find(report); r.Group != People {
		t.Fatal(r)
	}
	// A group that is off in Rules takes no mail.
	for _, to := range []string{"Suspicious", "Starred", "x"} {
		if err := e.a.SetPatternGroup("bot@x.example", report, to); err == nil {
			t.Fatal(to)
		}
	}
	rules, _ := e.st.Rules()
	for _, r := range rules {
		if r.Pattern == "**" {
			if err := e.a.DeleteRule(r.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	set("Patterns")
	if r := find(report); r.Group != Patterned || len(r.Decisions) != 0 {
		t.Fatal(r)
	}
}
