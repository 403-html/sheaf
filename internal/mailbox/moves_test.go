package mailbox

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/demo"
)

func put(t *testing.T, server *demo.Server, mails ...demo.Mail) {
	t.Helper()
	for _, mail := range mails {
		if err := server.Deliver(user, mail); err != nil {
			t.Fatal(err)
		}
	}
}

// Without a proof of the copy, the mail must stay where it is.
func TestCopyWithoutProof(t *testing.T) {
	for answer, isSafe := range map[string]bool{
		"OK done":                            false,
		"OK [COPYUID 1 1:2 5] done":          false, // not the same number of mails
		"OK [COPYUID 1 1:2 5:6] done":        true,
		"NO the folder is full, no copy now": false,
	} {
		server := &script{caps: "UIDPLUS", folders: plainFolders, answers: map[string]string{"UID COPY": answer}}
		session := server.open(t)
		if _, err := session.Folder("Work", false); err != nil {
			t.Fatal(err)
		}
		_, dest, err := session.Transfer([]uint32{1, 2}, "Trash")
		if (err == nil) != isSafe || server.heard("UID EXPUNGE 1:2") != isSafe || server.heard("UID STORE 1:2 +FLAGS.SILENT (\\Deleted)") != isSafe {
			t.Errorf("%s: %v, %v, %q", answer, dest, err, server.said)
		}
		if isSafe && (dest[1] != 5 || dest[2] != 6) {
			t.Error(dest)
		}
	}
}

func TestNoSafeMove(t *testing.T) {
	server := &script{folders: plainFolders}
	session := server.open(t)
	if _, _, err := session.Transfer([]uint32{1}, "Trash"); !errors.Is(err, ErrUnsafe) {
		t.Error(err)
	}
	if ok, err := session.Restore("Trash", Inbox, []Item{{UID: 1}}); !errors.Is(err, ErrUnsafe) || ok[0] {
		t.Error(ok, err)
	}
	if server.heard("UID") {
		t.Error("the server got a command for a mail:", server.said)
	}
}

func TestRestore(t *testing.T) {
	server, session := mem(t, imap.CapMove, imap.CapUIDPlus)
	put(t, server,
		demo.Mail{From: "a@b.example", Subject: "1", Folder: "Trash"},
		demo.Mail{From: "a@b.example", Subject: "2", Folder: "Trash"},
		demo.Mail{From: "a@b.example", Subject: "3"}, // the user already moved it back
		demo.Mail{From: "a@b.example", Subject: "4", Folder: "Trash", NoID: true})
	box, err := session.Folder("Trash", true)
	if err != nil {
		t.Fatal(err)
	}
	ok, err := session.Restore("Trash", Inbox, []Item{
		{"demo-1@example.com", box.Validity, 1},
		{"demo-2@example.com", box.Validity + 1, 9}, // the numbers of the folder are new
		{"demo-3@example.com", box.Validity, 9},
		{"demo-9@example.com", box.Validity, 9}, // it is gone
		{"", box.Validity + 1, 3},               // nobody can tell which mail this was
	})
	if err != nil || !slices.Equal(ok, []bool{true, true, true, false, false}) {
		t.Error(ok, err)
	}
	if inbox, trash := server.Count(user, Inbox), server.Count(user, "Trash"); inbox != 3 || trash != 1 {
		t.Error("inbox", inbox, "trash", trash)
	}
}

// A server can match each mail if the search has no text. An empty id must not find another mail.
func TestEmptyID(t *testing.T) {
	server := &script{caps: "MOVE", folders: plainFolders, answers: map[string]string{
		"UID SEARCH": "SEARCH 7\nOK done", "UID FETCH 7": "1 FETCH (UID 7 FLAGS () INTERNALDATE \"01-Jan-2026 10:00:00 +0000\" BODY[HEADER.FIELDS (From)] \"\")\nOK done"}}
	ok, err := server.open(t).Restore("Work", Inbox, []Item{{MessageID: "", Validity: 9, UID: 3}})
	if err != nil || ok[0] || server.heard("UID MOVE") {
		t.Error("another mail moved:", ok, err, server.said)
	}
}

// "All Mail" keeps every mail, so the inbox only gets a copy.
func TestAllMailKeepsIts(t *testing.T) {
	answers := map[string]string{"UID FETCH": "1 FETCH (UID 3 FLAGS () INTERNALDATE \"01-Jan-2026 10:00:00 +0000\" BODY[HEADER.FIELDS (Message-ID)] \"Message-ID: <x@y>\")\nOK done"}
	server := &script{caps: "MOVE", folders: []string{`(\All) "/" All`}, answers: answers}
	session := server.open(t)
	if ok, err := session.Restore("All", Inbox, []Item{{"x@y", 1, 3}}); err != nil || !ok[0] {
		t.Error(ok, err)
	}
	if err := session.ToInbox([]uint32{3}, "All"); err != nil {
		t.Error(err)
	}
	if server.heard("UID MOVE") || !server.heard("UID COPY 3") {
		t.Error(server.said)
	}
}

func TestSaveAndLocate(t *testing.T) {
	server, session := mem(t)
	validity, uid, err := session.Save("Drafts", []byte("Message-ID: <d@x.example>\r\nSubject: Hi\r\n\r\nText\r\n"), true)
	if err != nil || server.Count(user, "Drafts") != 1 {
		t.Fatal(validity, uid, err)
	}
	validity, uid, err = session.Locate("Drafts", "d@x.example")
	if err != nil || uid != 1 {
		t.Error(uid, err)
	}
	if body, err := session.Read("Drafts", validity, uid); err != nil || strings.TrimSpace(body.Text) != "Text" {
		t.Error(body, err)
	}
	if _, err := session.Read("Drafts", validity+1, uid); !errors.Is(err, ErrGone) {
		t.Error("a folder with new numbers:", err)
	}
	if _, err := session.Read("Drafts", validity, uid+1); !errors.Is(err, ErrGone) {
		t.Error("a mail that is gone:", err)
	}
	if _, _, err := session.Locate("Gone", "d@x.example"); err == nil {
		t.Error("a folder that is gone")
	}
	if _, _, err := session.Save("Gone", []byte("x"), false); err == nil {
		t.Error("a mail for a folder that is gone")
	}
}

// Another mail app, or the user there, can say that a mail is good.
func TestJunkMarks(t *testing.T) {
	head := ` INTERNALDATE "01-Jan-2026 10:00:00 +0000" BODY[HEADER.FIELDS (From)] "From: a@b.example")`
	for flags, want := range map[string]bool{"$Junk": true, "Junk": true, "$NotJunk": false, "$Junk NonJunk": false, `\Seen`: false} {
		server := &script{answers: map[string]string{"UID FETCH": "1 FETCH (UID 3 FLAGS (" + flags + ")" + head + "\n2 FETCH (UID 4 FLAGS ())\nOK done"}}
		msgs, err := server.open(t).Headers(&Box{Validity: 2}, []uint32{3, 4})
		if err != nil || len(msgs) != 1 || msgs[0].SpamFlag != want || msgs[0].UID != 3 || msgs[0].UIDValidity != 2 {
			t.Errorf("%s: %+v, %v", flags, msgs, err)
		}
	}
}
