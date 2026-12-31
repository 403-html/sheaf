package app

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

func TestShelve(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	put := func(folder, from, subj string) {
		t.Helper()
		if err := e.srv.Deliver("work", demo.Mail{Folder: folder, From: from, Subject: subj, At: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	gone := func(name string, want bool) {
		t.Helper()
		ac, err := e.a.account(1)
		if err != nil {
			t.Fatal(err)
		}
		s, release, err := e.a.lease(ac)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		if (s.Exists(name) != nil) != want {
			t.Fatal(name, "gone is not", want)
		}
	}
	e.scan()
	for _, q := range []FolderEdit{{1, "", "Old"}, {1, "Old", "Money"}, {1, "", "Mix"}, {1, "", "Untouched"}, {1, "", "Teczka"}} {
		if _, err := e.a.MakeFolder(q); err != nil {
			t.Fatal(err)
		}
	}
	const shop, ola = "Shop <news@shop.example>", "Ola <ola@home.example>"
	put("", shop, "One")
	put("Old/Money", shop, "Two")
	put("Mix", shop, "Three")
	put("Mix", ola, "Lunch")
	put("", shop, "Four")
	put("Teczka", shop, "Five")
	put("", ola, "Dinner")
	e.scan()
	if err := e.st.SetRule(store.Rule{Sender: "news@shop.example", Pattern: "**", Action: "group:Bank"}); err != nil {
		t.Fatal(err)
	}
	e.scan()
	l, err := e.a.Shelves()
	l = slices.DeleteFunc(l, func(s Shelf) bool { return s.Group == "" || len(s.Places) == 0 })
	if err != nil || len(l) != 1 || l[0].Group != "Bank" || l[0].Places[""] != 2 || l[0].Places["Mix"] != 1 || len(l[0].Places) != 4 {
		t.Fatal(l, err)
	}
	for _, bad := range [][]Shelving{nil, {{1, "Nope", "X"}}, {{1, "Bank", " "}}, {{1, "Bank", "a/b"}}, {{1, "Bank", "INBOX"}}, {{1, "Bank", "Sent"}}, {{1, "Bank", "Bank"}, {9, "HR", "Work"}}} {
		if r, err := e.a.Shelve(bad, true); err == nil {
			t.Fatal("no error", bad, r)
		}
	}
	e.count("work", "INBOX", 3)
	r, err := e.a.Shelve([]Shelving{{1, "Bank", "Bank"}}, true)
	if err != nil || r.Filed != 6 || r.Folders != 5 || len(r.Errors) > 0 {
		t.Fatal(r, err)
	}
	e.count("work", "Bank", 5)
	e.count("work", "INBOX", 2)
	for name, want := range map[string]bool{"Old": true, "Old/Money": true, "Mix": true, "Untouched": true, "Teczka": true} {
		gone(name, want)
	}
	// The mail is still in its group. A second run moves only new mail.
	put("", shop, "Six")
	e.scan()
	l, err = e.a.Shelves()
	l = slices.DeleteFunc(l, func(s Shelf) bool { return s.Group == "" || len(s.Places) == 0 })
	if err != nil || len(l) != 1 || l[0].Places["Bank"] != 5 || l[0].Places[""] != 1 {
		t.Fatal(l, err)
	}
	if r, err := e.a.Shelve([]Shelving{{1, "Bank", "Bank"}}, true); err != nil || r.Filed != 1 || r.Folders != 0 {
		t.Fatal(r, err)
	}
	// The undo log puts all back, also in a folder that is gone.
	s, err := e.a.State()
	if err != nil || len(s.Batches) != 3 {
		t.Fatal(s.Batches, err)
	}
	if n, miss, err := e.a.Undo(s.Batches[2].ID); n != 5 || miss != 0 || err != nil {
		t.Fatal(n, miss, err)
	}
	if n, miss, err := e.a.Undo(s.Batches[1].ID); n != 1 || miss != 0 || err != nil {
		t.Fatal(n, miss, err)
	}
	e.count("work", "Old/Money", 1)
	e.count("work", "Mix", 2)
	e.count("work", "Bank", 1)
}

// In Gmail the mail gets the label and leaves the inbox. Sheaf still shows it, and undo works.
func TestShelveGmail(t *testing.T) {
	was := mailbox.GmailCap
	mailbox.GmailCap = imap.CapUIDPlus
	defer func() { mailbox.GmailCap = was }()
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.send("work", "Shop <news@shop.example>", "Order %d", 3)
	e.send("work", "Ola <ola@home.example>", "Lunch %d", 1)
	e.scan()
	ac, _ := e.a.account(1)
	s, release, err := e.a.lease(ac)
	if err != nil || !s.Gmail() {
		t.Fatal(err)
	}
	for _, n := range []string{"Travel", "Personal", "Sent Mail"} {
		if err := s.Recreate(n); err != nil {
			t.Fatal(err)
		}
	}
	release()
	if err := e.srv.Deliver("work", demo.Mail{Folder: "Personal", From: "a@b.example", Subject: "Kept"}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.SetRule(store.Rule{Sender: "news@shop.example", Pattern: "**", Action: "group:Bank"}); err != nil {
		t.Fatal(err)
	}
	e.scan()
	r, err := e.a.Shelve([]Shelving{{1, "Bank", "Money"}}, true)
	if err != nil || r.Filed != 4 || r.Folders != 3 || len(r.Errors) > 0 {
		t.Fatal(r, err)
	}
	e.count("work", "INBOX", 2)
	e.count("work", "Money", 3)
	e.scan()
	l, _ := e.a.Shelves()
	l = slices.DeleteFunc(l, func(s Shelf) bool { return s.Group == "" })
	for _, x := range l {
		if want := map[bool]int{true: 3}[x.Account == 1 && x.Group == "Bank"]; x.Places["Money"] != want || x.Places[""] != 0 {
			t.Error("the labels are known:", x)
		}
	}
	if len(l) < 6 || len(l)%2 != 0 {
		t.Error("each account has each group:", l)
	}
	if r, err := e.a.Shelve([]Shelving{{1, "Bank", "Money"}}, true); err != nil || r.Filed != 0 {
		t.Error("the second time has no work:", r, err)
	}
	e.count("work", "Money", 3)
	defer func() {
		st, _ := e.a.State()
		for _, b := range st.Batches {
			if _, _, err := e.a.Undo(b.ID); err != nil {
				t.Error(err)
			}
		}
		e.count("work", "INBOX", 4)
		e.count("work", "Personal", 1)
		e.count("work", "Money", 0)
	}()
	if s.Exists("Travel") == nil || s.Exists("Personal") == nil || s.Exists("Sent Mail") == nil || s.Exists("Sent") != nil {
		t.Error("the old labels must go, and the real Sent stays")
	}
}

// With the switch on, a scan files new mail from any folder. A mail that the user brings back stays.
func TestFileNewMail(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.send("work", "Shop <news@shop.example>", "Order %d", 2)
	if err := e.st.SetRule(store.Rule{Sender: "news@shop.example", Pattern: "**", Action: "group:Bank"}); err != nil {
		t.Fatal(err)
	}
	e.scan()
	if _, err := e.a.MakeFolder(FolderEdit{1, "", "Sorted"}); err != nil {
		t.Fatal(err)
	}
	if r, err := e.a.Shelve([]Shelving{{1, "Bank", "Money"}, {1, "HR", "Work"}}, false); err != nil || r.Filed != 2 {
		t.Fatal(r, err)
	}
	if err := e.srv.Deliver("work", demo.Mail{Folder: "Sorted", From: "news@shop.example", Subject: "Order 8"}); err != nil {
		t.Fatal(err)
	}
	e.send("work", "Shop <news@shop.example>", "Order 9%d", 1)
	e.send("work", "Ola <ola@home.example>", "Lunch %d", 1)
	e.scan()
	e.count("work", "Money", 2) // the switch is off
	if err := errors.Join(e.a.SetPref("file", "1"), e.st.SetPref(keptPref(1), "Sorted")); err != nil {
		t.Fatal(err)
	}
	if err := e.srv.Deliver("work", demo.Mail{Folder: "Sorted", From: "eva@home.example", Subject: "Hi"}); err != nil {
		t.Fatal(err)
	}
	e.scan()
	e.count("work", "Money", 4)
	e.count("work", "Sorted", 0)
	e.count("work", "INBOX", 2) // Ola, and Eva from the folder of the provider
	s, _ := e.a.State()
	s.Batches = slices.DeleteFunc(s.Batches, func(b store.Batch) bool { return b.Folder != "Money" })
	if !s.Batches[0].Automatic {
		t.Error("the log must say that it was automatic")
	}
	if _, _, err := e.a.Undo(s.Batches[0].ID); err != nil {
		t.Fatal(err)
	}
	e.scan()
	e.count("work", "Money", 2)
}

// Mail that the user wrote is no person, also in the inbox if the app put it there. It goes to Sent.
func TestShelveOwnMail(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.scan()
	ac, _ := e.a.account(1)
	me := "me@demo.example"
	ac.FromAddr = me
	if err := e.st.SetSending(ac); err != nil {
		t.Fatal(err)
	}
	if _, err := e.a.MakeFolder(FolderEdit{1, "", "Firm"}); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(e.srv.Deliver("work", demo.Mail{Folder: "Firm", From: me, Subject: "Invoice"}), e.srv.Deliver("work", demo.Mail{From: me, Subject: "Fake"}),
		e.st.SetPref("file", "1"), e.st.SetPref(shelfPref(1), "[]"), e.st.SetPref(keptPref(1), "Firm")); err != nil {
		t.Fatal(err)
	}
	e.scan() // the switch empties "Firm" to the inbox
	e.count("work", "INBOX", 2)
	s, _ := e.a.State()
	people := 0
	for _, r := range s.Rows {
		if r.Group == People && !r.Mine {
			people += r.Counts[1]
		}
	}
	if people != 0 {
		t.Error("own mail is no person:", people)
	}
	if r, err := e.a.Shelve([]Shelving{{1, "sent", ""}, {1, "HR", "Work"}}, false); err != nil || r.Filed != 1 {
		t.Fatal(r, err)
	}
	e.count("work", "Sent", 1)
	e.count("work", "INBOX", 1)
	if p, _ := e.st.Prefs(); strings.Contains(p[shelfPref(1)], "sent") {
		t.Error("Sent is not for the switch")
	}
}
