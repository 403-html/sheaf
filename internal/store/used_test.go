package store

import (
	"path/filepath"
	"testing"

	"github.com/403-html/sheaf/internal/classify"
)

func TestUsed(t *testing.T) {
	storage, err := Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer storage.Close()
	uid := uint32(0)
	move := func(title, rule string, auto bool, to int, folder string, before int64) {
		t.Helper()
		batch, err := storage.NewBatch(1, title, rule, auto, to)
		if err != nil {
			t.Fatal(err)
		}
		uid++
		if err := storage.LogPending(batch, 1, folder, []*classify.Msg{{Account: 1, UID: uid, UIDValidity: 1, MessageID: "x"}}); err != nil {
			t.Fatal(err)
		}
		if _, err := storage.db.Exec(`UPDATE moves SET state='done' WHERE batch_id=?`, batch); err != nil {
			t.Fatal(err)
		}
		if _, err := storage.db.Exec(`UPDATE batches SET at=? WHERE id=?`, before, batch); err != nil {
			t.Fatal(err)
		}
	}
	for _, rule := range []Rule{{Sender: "a@x", Pattern: "n ?", Action: "archive"}, {Sender: "b@x", Pattern: "**", Action: "spam"}, {Sender: "c@x", Pattern: "? **", Action: "keep"}, {Account: 2, Sender: "d@x", Pattern: "**", Action: "archive"}} {
		if err := storage.SetRule(rule); err != nil {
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
	sizes, err := storage.Used()
	if err != nil || len(sizes) != 2 || sizes["r1"] != (Use{500, 2}) || sizes["r2"] != (Use{300, 1}) {
		t.Fatal(sizes, err)
	}
	// A cleaned log keeps these numbers, the pending moves, and what the user put back.
	if _, err := storage.db.Exec(`UPDATE moves SET state='undone', message_id='back' WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.db.Exec(`UPDATE moves SET state='pending' WHERE id=9`); err != nil {
		t.Fatal(err)
	}
	was, _ := storage.LogSize()
	for _, test := range []struct {
		acct, until int64
		want        int
	}{{2, 1000, 0}, {1, 99, 0}, {1, 400, 5}, {0, 1000, 3}, {0, 1000, 0}} {
		if i, err := storage.CleanLog(test.acct, test.until); err != nil || i.Entries != test.want || i.Mails != test.want {
			t.Fatal(test, i, err)
		}
		if oneSizes, err := storage.Used(); err != nil || len(oneSizes) != 2 || oneSizes["r1"] != (Use{500, 2}) || oneSizes["r2"] != (Use{300, 1}) {
			t.Fatal(test, oneSizes, err)
		}
	}
	if batches, err := storage.Batches(); err != nil || len(batches) != 1 || was[1] <= 0 {
		t.Fatal(batches, was, err)
	}
	if set, err := storage.Undone(1); err != nil || !set["back"] || len(set) != 1 {
		t.Fatal(set, err)
	}
}
