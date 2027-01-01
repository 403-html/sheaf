package app

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/compose"
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/moves"
	"github.com/403-html/sheaf/internal/rules"
	"github.com/403-html/sheaf/internal/store"
)

const full = "the disk is full"

// refuse makes each change of a table fail, as on a full disk. The result takes this back.
func (e *env) refuse(change, table string) (repair func()) {
	e.t.Helper()
	db, err := sql.Open("sqlite", e.db)
	if err != nil {
		e.t.Fatal(err)
	}
	run := func(text string) {
		e.t.Helper()
		if _, err := db.Exec(text); err != nil {
			e.t.Fatal(err)
		}
	}
	run("CREATE TRIGGER stop BEFORE " + change + " ON " + table + " BEGIN SELECT RAISE(ABORT, '" + full + "'); END")
	return func() { run("DROP TRIGGER stop"); db.Close() }
}

func (e *env) wantFull(what string, err error) {
	e.t.Helper()
	if err == nil || !strings.Contains(err.Error(), full) {
		e.t.Errorf("%s: %v", what, err)
	}
}

// A rule that is not saved must not move a mail.
func TestRuleIsNotSaved(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", bot, "Report number %d is ready", 4)
	env.scan()
	_, row := env.row(groups.Patterned)
	repair := env.refuse("INSERT", "rules")
	_, err := env.a.DecideStep(moves.Request{Key: row.Key, Action: "always", Seen: -1})
	env.wantFull("decide", err)
	_, err = env.a.TimedStep(rules.Timed{Sender: row.Sender, Pattern: row.Pattern})
	env.wantFull("rule", err)
	repair()
	env.count("work", "INBOX", 4)
}

func TestLockIsNotSaved(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", "Bank <info@mbank.pl>", "Statement number %d is ready", 4)
	env.scan()
	_, row := env.row(groups.Patterned)
	defer env.refuse("INSERT", "builtins")()
	_, err := env.a.DecideStep(moves.Request{Key: row.Key, Action: "always", Seen: -1})
	env.wantFull("decide", err)
	env.count("work", "INBOX", 4)
}

// Without the database, each step says so.
func TestClosedStore(t *testing.T) {
	env := setup(t)
	env.scan()
	env.a.Lists.Drop()
	env.st.Close()
	results, errs := env.a.DecideSteps([]moves.Request{{Key: "a"}, {Key: "b"}})
	if results[0] != nil || results[1] != nil || errs[0] == nil || errs[1] == nil {
		t.Error("decide", results, errs)
	}
	results, errs = env.a.TimedSteps([]rules.Timed{{Sender: "a"}, {Sender: "b"}})
	if results[0] != nil || results[1] != nil || errs[0] == nil || errs[1] == nil {
		t.Error("rule", results, errs)
	}
}

func TestScanResultIsNotSaved(t *testing.T) {
	env := setup(t)
	defer env.refuse("UPDATE", "accounts")()
	result, err := env.a.Scan()
	if err != nil || !strings.Contains(strings.Join(result.Errors, "\n"), full) {
		t.Error(result, err)
	}
}

// The password of an account that is not saved must not stay.
func TestAccountIsNotSaved(t *testing.T) {
	env := setup(t, imap.CapMove)
	if err := env.srv.AddUser("new"); err != nil {
		t.Fatal(err)
	}
	keys := &keyList{}
	env.a.Secrets = keys
	defer env.refuse("INSERT", "accounts")()
	_, err := env.a.AddAccount(store.Account{Kind: "work", Host: "127.0.0.1", Port: env.srv.Port, Security: "tls", Username: "new"}, "demo")
	if env.wantFull("account", err); len(keys.gone) != 1 {
		t.Error("the password stays", keys.gone)
	}
}

type keyList struct {
	secrets
	gone []string
}

func (k *keyList) Delete(name string) error { k.gone = append(k.gone, name); return nil }

// An undo log that cannot be cleaned does not stop a move.
func TestEmptyEntryStays(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", bot, "Report number %d is ready", 4)
	env.scan()
	_, row := env.row(groups.Patterned)
	if err := env.st.SetPref("x", "1"); err != nil {
		t.Fatal(err)
	}
	if _, err := env.st.NewBatch(1, "empty", "", false, store.ToArchive); err != nil {
		t.Fatal(err)
	}
	repair := env.refuse("DELETE", "batches")
	moved, err := env.a.Move(env.work(), []core.Job{{Title: "x", Msgs: row.Msgs}}, false, store.ToArchive)
	repair()
	if moved != 4 || err != nil {
		t.Error(moved, err)
	}
	env.count("work", "Archive", 4)
}

// The mails are gone from the folder, but the log could not say so. The next scan does.
func TestMoveIsNotWrittenDown(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", bot, "Report number %d is ready", 4)
	env.scan()
	_, row := env.row(groups.Patterned)
	repair := env.refuse("UPDATE", "moves")
	_, err := env.a.Move(env.work(), []core.Job{{Title: "x", Msgs: row.Msgs}}, false, store.ToArchive)
	env.wantFull("move", err)
	repair()
	env.scan()
	state, _ := env.a.State()
	if restored, missing, err := env.undo(state.Batches[0].ID); restored != 4 || missing != 0 || err != nil {
		t.Error(restored, missing, err)
	}
}

// The program ends, the server hangs and the disk is full. It must still end.
func TestNothingKeepsTheMail(t *testing.T) {
	env, _ := sendSetup(t)
	env.scan()
	defer env.refuse("INSERT", "unsaved")()
	offline := New(env.st, noPassword{}, true)
	if _, err := offline.Queue(compose.Draft{Account: 1, To: "ben@x.example", Subject: "Lost", Files: []mailbox.File{}}); err != nil {
		t.Fatal(err)
	}
	offline.Flush()
	if kept, err := env.st.Unsaved(1); len(kept) != 0 || err != nil {
		t.Error(kept, err)
	}
}

// work is the first account.
func (e *env) work() store.Account {
	e.t.Helper()
	account, err := e.a.Account(1)
	if err != nil {
		e.t.Fatal(err)
	}
	return account
}
