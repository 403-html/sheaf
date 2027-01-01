package app

import (
	"errors"
	"fmt"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/mailbox"
)

func TestFolderEdit(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	if err := env.srv.AddFolder("work", "Archive"); err != nil {
		t.Fatal(err)
	}
	env.scan()
	make := func(parent, name, want string) {
		t.Helper()
		if got, err := makeFolder(env.a, FolderEdit{1, parent, name}); got != want || err != nil {
			t.Fatal(got, err)
		}
	}
	make("", "Firma Ł&B", "Firma Ł&B")
	make("Firma Ł&B", "2026", "Firma Ł&B/2026")
	for _, bad := range []string{"", " ", "a/b", "INBOX", "x*", "firma ł&b"} {
		if _, err := makeFolder(env.a, FolderEdit{1, "", bad}); err == nil {
			t.Error("accepted", bad)
		}
	}
	put := func(folder string, count int, mail demo.Mail) {
		t.Helper()
		for i := range count {
			mail.Folder, mail.From, mail.Subject = folder, "Boss <boss@firm.example>", fmt.Sprintf("Plan %d", i)
			if err := env.srv.Deliver("work", mail); err != nil {
				t.Fatal(err)
			}
		}
	}
	put("Firma Ł&B", 3, demo.Mail{})
	put("Firma Ł&B", 1, demo.Mail{Flagged: true})
	put("Firma Ł&B", 1, demo.Mail{NoID: true})
	put("Firma Ł&B/2026", 2, demo.Mail{})
	env.scan()

	// The server deletes the mail with its folder, so only an empty folder can go.
	account, _ := env.a.account(1)
	session, release, err := env.a.lease(account)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := session.RemoveFolder("Firma Ł&B"); !errors.Is(err, mailbox.ErrFolderParent) {
		t.Fatal(err)
	}
	if err := session.RemoveFolder("Firma Ł&B/2026"); !errors.Is(err, mailbox.ErrFolderFull) {
		t.Fatal(err)
	}
	env.count("work", "Firma Ł&B", 5)
	env.count("work", "Firma Ł&B/2026", 2)
	make("", "Empty", "Empty")
	if err := session.RemoveFolder("Empty"); err != nil || session.Exists("Empty") == nil {
		t.Fatal(err)
	}
}
