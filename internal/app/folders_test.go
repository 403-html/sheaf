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
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	if err := e.srv.AddFolder("work", "Archive"); err != nil {
		t.Fatal(err)
	}
	e.scan()
	make := func(parent, name, want string) {
		t.Helper()
		if got, err := e.a.MakeFolder(FolderEdit{1, parent, name}); got != want || err != nil {
			t.Fatal(got, err)
		}
	}
	make("", "Firma Ł&B", "Firma Ł&B")
	make("Firma Ł&B", "2026", "Firma Ł&B/2026")
	for _, bad := range []string{"", " ", "a/b", "INBOX", "x*", "firma ł&b"} {
		if _, err := e.a.MakeFolder(FolderEdit{1, "", bad}); err == nil {
			t.Error("accepted", bad)
		}
	}
	put := func(folder string, n int, m demo.Mail) {
		t.Helper()
		for i := range n {
			m.Folder, m.From, m.Subject = folder, "Boss <boss@firm.example>", fmt.Sprintf("Plan %d", i)
			if err := e.srv.Deliver("work", m); err != nil {
				t.Fatal(err)
			}
		}
	}
	put("Firma Ł&B", 3, demo.Mail{})
	put("Firma Ł&B", 1, demo.Mail{Flagged: true})
	put("Firma Ł&B", 1, demo.Mail{NoID: true})
	put("Firma Ł&B/2026", 2, demo.Mail{})
	e.scan()

	// The server deletes the mail with its folder, so only an empty folder can go.
	ac, _ := e.a.account(1)
	s, release, err := e.a.lease(ac)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := s.RemoveFolder("Firma Ł&B"); !errors.Is(err, mailbox.ErrFolderParent) {
		t.Fatal(err)
	}
	if err := s.RemoveFolder("Firma Ł&B/2026"); !errors.Is(err, mailbox.ErrFolderFull) {
		t.Fatal(err)
	}
	e.count("work", "Firma Ł&B", 5)
	e.count("work", "Firma Ł&B/2026", 2)
	make("", "Empty", "Empty")
	if err := s.RemoveFolder("Empty"); err != nil || s.Exists("Empty") == nil {
		t.Fatal(err)
	}
}
