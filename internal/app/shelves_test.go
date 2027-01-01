package app

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/shelves"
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
		account, err := env.a.Account(1)
		if err != nil {
			t.Fatal(err)
		}
		session, release, err := env.a.Lease(account)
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
		if _, err := makeFolder(env.a, edit); err != nil {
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
	shelfList, err := env.a.Shelves()
	shelfList = slices.DeleteFunc(shelfList, func(shelf shelves.Shelf) bool { return shelf.Group == "" || len(shelf.Places) == 0 })
	if err != nil || len(shelfList) != 1 || shelfList[0].Group != "Bank" || shelfList[0].Places[""] != 2 || shelfList[0].Places["Mix"] != 1 || len(shelfList[0].Places) != 4 {
		t.Fatal(shelfList, err)
	}
	for _, bad := range [][]shelves.Shelving{nil, {{Account: 1, Group: "Nope", Folder: "X"}}, {{Account: 1, Group: "Bank", Folder: " "}}, {{Account: 1, Group: "Bank", Folder: "a/b"}}, {{Account: 1, Group: "Bank", Folder: "INBOX"}}, {{Account: 1, Group: "Bank", Folder: "Sent"}}, {{Account: 1, Group: "Bank", Folder: "Bank"}, {Account: 9, Group: "HR", Folder: "Work"}}} {
		if result, err := env.a.Shelve(bad, true); err == nil {
			t.Fatal("no error", bad, result)
		}
	}
	env.count("work", "INBOX", 3)
	oneResult, err := env.a.Shelve([]shelves.Shelving{{Account: 1, Group: "Bank", Folder: "Bank"}}, true)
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
	shelfList, err = env.a.Shelves()
	shelfList = slices.DeleteFunc(shelfList, func(shelf shelves.Shelf) bool { return shelf.Group == "" || len(shelf.Places) == 0 })
	if err != nil || len(shelfList) != 1 || shelfList[0].Places["Bank"] != 5 || shelfList[0].Places[""] != 1 {
		t.Fatal(shelfList, err)
	}
	if result, err := env.a.Shelve([]shelves.Shelving{{Account: 1, Group: "Bank", Folder: "Bank"}}, true); err != nil || result.Filed != 1 || result.Folders != 0 {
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
	account, _ := env.a.Account(1)
	session, release, err := env.a.Lease(account)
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
	result, err := env.a.Shelve([]shelves.Shelving{{Account: 1, Group: "Bank", Folder: "Money"}}, true)
	if err != nil || result.Filed != 4 || result.Folders != 3 || len(result.Errors) > 0 {
		t.Fatal(result, err)
	}
	env.count("work", "INBOX", 2)
	env.count("work", "Money", 3)
	env.scan()
	shelfList, _ := env.a.Shelves()
	shelfList = slices.DeleteFunc(shelfList, func(shelf shelves.Shelf) bool { return shelf.Group == "" })
	for _, first := range shelfList {
		if want := map[bool]int{true: 3}[first.Account == 1 && first.Group == "Bank"]; first.Places["Money"] != want || first.Places[""] != 0 {
			t.Error("the labels are known:", first)
		}
	}
	if len(shelfList) < 6 || len(shelfList)%2 != 0 {
		t.Error("each account has each group:", shelfList)
	}
	if oneResult, err := env.a.Shelve([]shelves.Shelving{{Account: 1, Group: "Bank", Folder: "Money"}}, true); err != nil || oneResult.Filed != 0 {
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
	if _, err := makeFolder(env.a, FolderEdit{1, "", "Sorted"}); err != nil {
		t.Fatal(err)
	}
	if result, err := env.a.Shelve([]shelves.Shelving{{Account: 1, Group: "Bank", Folder: "Money"}, {Account: 1, Group: "HR", Folder: "Work"}}, false); err != nil || result.Filed != 2 {
		t.Fatal(result, err)
	}
	if err := env.srv.Deliver("work", demo.Mail{Folder: "Sorted", From: "news@shop.example", Subject: "Order 8"}); err != nil {
		t.Fatal(err)
	}
	env.send("work", "Shop <news@shop.example>", "Order 9%d", 1)
	env.send("work", "Ola <ola@home.example>", "Lunch %d", 1)
	env.scan()
	env.count("work", "Money", 2) // the switch is off
	if err := errors.Join(env.a.SetPref("file", "1"), env.st.SetPref("kept:1", "Sorted")); err != nil {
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
	account, _ := env.a.Account(1)
	own := "me@demo.example"
	account.FromAddr = own
	if err := env.st.SetSending(account); err != nil {
		t.Fatal(err)
	}
	if _, err := makeFolder(env.a, FolderEdit{1, "", "Firm"}); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(env.srv.Deliver("work", demo.Mail{Folder: "Firm", From: own, Subject: "Invoice"}), env.srv.Deliver("work", demo.Mail{From: own, Subject: "Fake"}),
		env.st.SetPref("file", "1"), env.st.SetPref("shelf:1", "[]"), env.st.SetPref("kept:1", "Firm")); err != nil {
		t.Fatal(err)
	}
	env.scan() // the switch empties "Firm" to the inbox
	env.count("work", "INBOX", 2)
	state, _ := env.a.State()
	people := 0
	for _, row := range state.Rows {
		if row.Group == groups.People && !row.Mine {
			people += row.Counts[1]
		}
	}
	if people != 0 {
		t.Error("own mail is no person:", people)
	}
	if result, err := env.a.Shelve([]shelves.Shelving{{Account: 1, Group: "sent", Folder: ""}, {Account: 1, Group: "HR", Folder: "Work"}}, false); err != nil || result.Filed != 1 {
		t.Fatal(result, err)
	}
	env.count("work", "Sent", 1)
	env.count("work", "INBOX", 1)
	if prefs, _ := env.st.Prefs(); strings.Contains(prefs["shelf:1"], "sent") {
		t.Error("Sent is not for the switch")
	}
}
