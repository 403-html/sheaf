package store

import (
	"path/filepath"
	"testing"

	"github.com/403-html/sheaf/internal/classify"
)

func TestUsed(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	uid := uint32(0)
	move := func(title, rule string, auto bool, to int, folder string, at int64) {
		t.Helper()
		b, err := s.NewBatch(1, title, rule, auto, to)
		if err != nil {
			t.Fatal(err)
		}
		uid++
		if err := s.LogPending(b, 1, folder, []*classify.Msg{{Account: 1, UID: uid, UIDValidity: 1, MessageID: "x"}}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(`UPDATE moves SET state='done' WHERE batch_id=?`, b); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(`UPDATE batches SET at=? WHERE id=?`, at, b); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range []Rule{{Sender: "a@x", Pattern: "n ?", Action: "archive"}, {Sender: "b@x", Pattern: "**", Action: "spam"}, {Sender: "c@x", Pattern: "? **", Action: "keep"}, {Account: 2, Sender: "d@x", Pattern: "**", Action: "archive"}} {
		if err := s.SetRule(r); err != nil {
			t.Fatal(err)
		}
	}
	move("other title", "r1", true, ToArchive, "A", 500)
	move("a@x: n ?", "", true, ToArchive, "A", 400)  // before the column
	move("a@x: n ?", "", false, ToArchive, "A", 900) // by hand, before the rule
	move("a@x: n ?", "", true, ToSpam, "S", 950)     // another target
	move("b@x: **", "r99", true, ToSpam, "S", 300)   // a replaced rule
	move("c@x: ? **", "", true, ToArchive, "A", 300)
	move("d@x: **", "", true, ToArchive, "A", 300) // another account
	move("f@x", "", true, ToFolder, "F", 200)
	move("f@x", "", false, ToFolder, "F", 100) // by hand
	u, err := s.Used()
	if err != nil || len(u) != 2 || u["r1"] != (Use{500, 2}) || u["r2"] != (Use{300, 1}) {
		t.Fatal(u, err)
	}
	// A cleaned log keeps these numbers, the pending moves, and what the user put back.
	if _, err := s.db.Exec(`UPDATE moves SET state='undone', message_id='back' WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE moves SET state='pending' WHERE id=9`); err != nil {
		t.Fatal(err)
	}
	was, _ := s.LogSize()
	for _, c := range []struct {
		acct, until int64
		want        int
	}{{2, 1000, 0}, {1, 99, 0}, {1, 400, 5}, {0, 1000, 3}, {0, 1000, 0}} {
		if i, err := s.CleanLog(c.acct, c.until); err != nil || i.Entries != c.want || i.Mails != c.want {
			t.Fatal(c, i, err)
		}
		if u, err := s.Used(); err != nil || len(u) != 2 || u["r1"] != (Use{500, 2}) || u["r2"] != (Use{300, 1}) {
			t.Fatal(c, u, err)
		}
	}
	if b, err := s.Batches(); err != nil || len(b) != 1 || was[1] <= 0 {
		t.Fatal(b, was, err)
	}
	if m, err := s.Undone(1); err != nil || !m["back"] || len(m) != 1 {
		t.Fatal(m, err)
	}
}
