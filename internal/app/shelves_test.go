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
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	put := func(folder, from, subj string) {
		t.Helper()
		if err := env.srv.Deliver("work", demo.Mail{Folder: folder, From: from, Subject: subj, At: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	gone := func(name string, want bool) {
		t.Helper()
		account, err := env.a.account(1)
		if err != nil {
			t.Fatal(err)
		}
		session, release, err := env.a.lease(account)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		if (session.Exists(name) != nil) != want {
			t.Fatal(name, "gone is not", want)
		}
	}
	env.scan()
	for _, edit := range []FolderEdit{{1, "", "Old"}, {1, "Old", "Money"}, {1, "", "Mix"}, {1, "", "Untouched"}, {1, "", "Teczka"}} {
		if _, err := env.a.MakeFolder(edit); err != nil {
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
	env.scan()
	if err := env.st.SetRule(store.Rule{Sender: "news@shop.example", Pattern: "**", Action: "group:Bank"}); err != nil {
		t.Fatal(err)
	}
	env.scan()
	shelves, err := env.a.Shelves()
	shelves = slices.DeleteFunc(shelves, func(shelf Shelf) bool { return shelf.Group == "" || len(shelf.Places) == 0 })
	if err != nil || len(shelves) != 1 || shelves[0].Group != "Bank" || shelves[0].Places[""] != 2 || shelves[0].Places["Mix"] != 1 || len(shelves[0].Places) != 4 {
		t.Fatal(shelves, err)
	}
	for _, bad := range [][]Shelving{nil, {{1, "Nope", "X"}}, {{1, "Bank", " "}}, {{1, "Bank", "a/b"}}, {{1, "Bank", "INBOX"}}, {{1, "Bank", "Sent"}}, {{1, "Bank", "Bank"}, {9, "HR", "Work"}}} {
		if result, err := env.a.Shelve(bad, true); err == nil {
			t.Fatal("no error", bad, result)
		}
	}
	env.count("work", "INBOX", 3)
	oneResult, err := env.a.Shelve([]Shelving{{1, "Bank", "Bank"}}, true)
	if err != nil || oneResult.Filed != 6 || oneResult.Folders != 5 || len(oneResult.Errors) > 0 {
		t.Fatal(oneResult, err)
	}
	env.count("work", "Bank", 5)
	env.count("work", "INBOX", 2)
	for name, want := range map[string]bool{"Old": true, "Old/Money": true, "Mix": true, "Untouched": true, "Teczka": true} {
		gone(name, want)
	}
	// The mail is still in its group. A second run moves only new mail.
	put("", shop, "Six")
	env.scan()
	shelves, err = env.a.Shelves()
	shelves = slices.DeleteFunc(shelves, func(shelf Shelf) bool { return shelf.Group == "" || len(shelf.Places) == 0 })
	if err != nil || len(shelves) != 1 || shelves[0].Places["Bank"] != 5 || shelves[0].Places[""] != 1 {
		t.Fatal(shelves, err)
	}
	if result, err := env.a.Shelve([]Shelving{{1, "Bank", "Bank"}}, true); err != nil || result.Filed != 1 || result.Folders != 0 {
		t.Fatal(result, err)
	}
	// The undo log puts all back, also in a folder that is gone.
	state, err := env.a.State()
	if err != nil || len(state.Batches) != 3 {
		t.Fatal(state.Batches, err)
	}
	if count, miss, err := env.a.Undo(state.Batches[2].ID); count != 5 || miss != 0 || err != nil {
		t.Fatal(count, miss, err)
	}
	if count, miss, err := env.a.Undo(state.Batches[1].ID); count != 1 || miss != 0 || err != nil {
		t.Fatal(count, miss, err)
	}
	env.count("work", "Old/Money", 1)
	env.count("work", "Mix", 2)
	env.count("work", "Bank", 1)
}

// In Gmail the mail gets the label and leaves the inbox. Sheaf still shows it, and undo works.
func TestShelveGmail(t *testing.T) {
	was := mailbox.GmailCap
	mailbox.GmailCap = imap.CapUIDPlus
	defer func() { mailbox.GmailCap = was }()
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", "Shop <news@shop.example>", "Order %d", 3)
	env.send("work", "Ola <ola@home.example>", "Lunch %d", 1)
	env.scan()
	account, _ := env.a.account(1)
	session, release, err := env.a.lease(account)
	if err != nil || !session.Gmail() {
		t.Fatal(err)
	}
	for _, name := range []string{"Travel", "Personal", "Sent Mail"} {
		if err := session.Recreate(name); err != nil {
			t.Fatal(err)
		}
	}
	release()
	if err := env.srv.Deliver("work", demo.Mail{Folder: "Personal", From: "a@b.example", Subject: "Kept"}); err != nil {
		t.Fatal(err)
	}
	if err := env.st.SetRule(store.Rule{Sender: "news@shop.example", Pattern: "**", Action: "group:Bank"}); err != nil {
		t.Fatal(err)
	}
	env.scan()
	result, err := env.a.Shelve([]Shelving{{1, "Bank", "Money"}}, true)
	if err != nil || result.Filed != 4 || result.Folders != 3 || len(result.Errors) > 0 {
		t.Fatal(result, err)
	}
	env.count("work", "INBOX", 2)
	env.count("work", "Money", 3)
	env.scan()
	shelves, _ := env.a.Shelves()
	shelves = slices.DeleteFunc(shelves, func(shelf Shelf) bool { return shelf.Group == "" })
	for _, first := range shelves {
		if want := map[bool]int{true: 3}[first.Account == 1 && first.Group == "Bank"]; first.Places["Money"] != want || first.Places[""] != 0 {
			t.Error("the labels are known:", first)
		}
	}
	if len(shelves) < 6 || len(shelves)%2 != 0 {
		t.Error("each account has each group:", shelves)
	}
	if oneResult, err := env.a.Shelve([]Shelving{{1, "Bank", "Money"}}, true); err != nil || oneResult.Filed != 0 {
		t.Error("the second time has no work:", oneResult, err)
	}
	env.count("work", "Money", 3)
	defer func() {
		state, _ := env.a.State()
		for _, batch := range state.Batches {
			if _, _, err := env.a.Undo(batch.ID); err != nil {
				t.Error(err)
			}
		}
		env.count("work", "INBOX", 4)
		env.count("work", "Personal", 1)
		env.count("work", "Money", 0)
	}()
	if session.Exists("Travel") == nil || session.Exists("Personal") == nil || session.Exists("Sent Mail") == nil || session.Exists("Sent") != nil {
		t.Error("the old labels must go, and the real Sent stays")
	}
}

// With the switch on, a scan files new mail from any folder. A mail that the user brings back stays.
func TestFileNewMail(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", "Shop <news@shop.example>", "Order %d", 2)
	if err := env.st.SetRule(store.Rule{Sender: "news@shop.example", Pattern: "**", Action: "group:Bank"}); err != nil {
		t.Fatal(err)
	}
	env.scan()
	if _, err := env.a.MakeFolder(FolderEdit{1, "", "Sorted"}); err != nil {
		t.Fatal(err)
	}
	if result, err := env.a.Shelve([]Shelving{{1, "Bank", "Money"}, {1, "HR", "Work"}}, false); err != nil || result.Filed != 2 {
		t.Fatal(result, err)
	}
	if err := env.srv.Deliver("work", demo.Mail{Folder: "Sorted", From: "news@shop.example", Subject: "Order 8"}); err != nil {
		t.Fatal(err)
	}
	env.send("work", "Shop <news@shop.example>", "Order 9%d", 1)
	env.send("work", "Ola <ola@home.example>", "Lunch %d", 1)
	env.scan()
	env.count("work", "Money", 2) // the switch is off
	if err := errors.Join(env.a.SetPref("file", "1"), env.st.SetPref(keptPref(1), "Sorted")); err != nil {
		t.Fatal(err)
	}
	if err := env.srv.Deliver("work", demo.Mail{Folder: "Sorted", From: "eva@home.example", Subject: "Hi"}); err != nil {
		t.Fatal(err)
	}
	env.scan()
	env.count("work", "Money", 4)
	env.count("work", "Sorted", 0)
	env.count("work", "INBOX", 2) // Ola, and Eva from the folder of the provider
	state, _ := env.a.State()
	state.Batches = slices.DeleteFunc(state.Batches, func(batch store.Batch) bool { return batch.Folder != "Money" })
	if !state.Batches[0].Automatic {
		t.Error("the log must say that it was automatic")
	}
	if _, _, err := env.a.Undo(state.Batches[0].ID); err != nil {
		t.Fatal(err)
	}
	env.scan()
	env.count("work", "Money", 2)
}

// Mail that the user wrote is no person, also in the inbox if the app put it there. It goes to Sent.
func TestShelveOwnMail(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.scan()
	account, _ := env.a.account(1)
	own := "me@demo.example"
	account.FromAddr = own
	if err := env.st.SetSending(account); err != nil {
		t.Fatal(err)
	}
	if _, err := env.a.MakeFolder(FolderEdit{1, "", "Firm"}); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(env.srv.Deliver("work", demo.Mail{Folder: "Firm", From: own, Subject: "Invoice"}), env.srv.Deliver("work", demo.Mail{From: own, Subject: "Fake"}),
		env.st.SetPref("file", "1"), env.st.SetPref(shelfPref(1), "[]"), env.st.SetPref(keptPref(1), "Firm")); err != nil {
		t.Fatal(err)
	}
	env.scan() // the switch empties "Firm" to the inbox
	env.count("work", "INBOX", 2)
	state, _ := env.a.State()
	people := 0
	for _, row := range state.Rows {
		if row.Group == People && !row.Mine {
			people += row.Counts[1]
		}
	}
	if people != 0 {
		t.Error("own mail is no person:", people)
	}
	if result, err := env.a.Shelve([]Shelving{{1, "sent", ""}, {1, "HR", "Work"}}, false); err != nil || result.Filed != 1 {
		t.Fatal(result, err)
	}
	env.count("work", "Sent", 1)
	env.count("work", "INBOX", 1)
	if prefs, _ := env.st.Prefs(); strings.Contains(prefs[shelfPref(1)], "sent") {
		t.Error("Sent is not for the switch")
	}
}
