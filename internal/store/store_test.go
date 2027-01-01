package store

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/403-html/sheaf/internal/classify"
)

// A database from the first version must open and keep the accounts.
func TestUpgrade(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schema + `
	 INSERT INTO accounts(name,kind,host,port,security,username) VALUES('a','work','h',993,'tls','u');
	 INSERT INTO messages(account_id,uidvalidity,uid,message_id,from_name,from_addr,many_from,subject,date,flagged,auto,list_unsub,list_post,dmarc_fail)
	  VALUES(1,1,1,'id','n','a@b.c',0,'s',1,0,'',0,0,0);`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for i := range 2 {
		storage, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		acc, accErr := storage.Accounts()
		msgs, msgsErr := storage.Messages(Inbox)
		if accErr != nil || msgsErr != nil || len(acc) != 1 || len(msgs) != i || acc[0].SMTPPort != 465 {
			t.Fatal(acc, msgs, accErr, msgsErr)
		}
		// The first open drops the old copy of the mails. The next one keeps it.
		if err := storage.AddMessages(Inbox, 1, []*classify.Msg{{UID: 1}}); err != nil {
			t.Fatal(err)
		}
		storage.Close()
	}
}

// A removed account leaves no readable data in the files.
func TestRemoveAccountLeavesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	storage, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer storage.Close()
	const mark = "zzsecretzz"
	for _, query := range []string{
		`INSERT INTO accounts(id,name,kind,host,port,security,username) VALUES(1,'a','work','h',1,'tls','zzsecretzz'),(2,'b','private','h',1,'tls','other')`,
		`INSERT INTO marks VALUES('work','zzsecretzz','automated',''),('private','stays','automated','')`,
		`INSERT INTO unsubs VALUES('work','zzsecretzz',1)`,
		`INSERT INTO unsaved(account_id,raw) VALUES(1,CAST('zzsecretzz' AS BLOB))`,
		`INSERT INTO rules(account_id,sender,pattern,action,at) VALUES(1,'zzsecretzz','p','keep',1),(0,'shared','p','keep',1)`,
		`INSERT INTO builtins VALUES('HR','{"off":true}')`,
	} {
		if _, err := storage.db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	count := func(want int) {
		t.Helper()
		var oneCount int
		if err := storage.db.QueryRow(`SELECT (SELECT COUNT(*) FROM marks)+(SELECT COUNT(*) FROM rules)+(SELECT COUNT(*) FROM builtins)+(SELECT COUNT(*) FROM unsubs)`).Scan(&oneCount); err != nil || oneCount != want {
			t.Fatal(oneCount, err)
		}
	}
	if err := storage.RemoveAccount(1); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{path, path + "-wal"} {
		if data, _ := os.ReadFile(folder); bytes.Contains(data, []byte(mark)) {
			t.Error("still readable in", folder)
		}
	}
	count(3)
	if err := storage.RemoveAccount(2); err != nil {
		t.Fatal(err)
	}
	count(0)
}

// Version 3 adds the folder to two keys. The undo log must survive.
func TestUpgradeKeepsUndoLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schema + `
	 INSERT INTO accounts(name,kind,host,port,security,username) VALUES('a','work','h',993,'tls','u');
	 INSERT INTO messages(id,account_id,uidvalidity,uid,message_id,from_name,from_addr,many_from,subject,date,flagged,auto,list_unsub,list_post,dmarc_fail)
	  VALUES(41,1,1,1,'id','n','a@b.c',0,'s',1,0,'',0,0,0);
	 INSERT INTO batches VALUES(7,1,'t',0,1);
	 INSERT INTO moves VALUES(9,7,1,'mid',1,5,'Archive',2,6,'done');
	 PRAGMA user_version=2;`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	for range 2 {
		storage, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		msgs, msgsErr := storage.Messages(Inbox)
		_, moves, oneErr := storage.BatchMoves(7)
		if msgsErr != nil || oneErr != nil || len(msgs) != 1 || msgs[0].ID != 41 || len(moves) != 1 || moves[0] != (Move{9, "mid", "", 5, "Archive", 2, 6, "done"}) {
			t.Fatal(msgs, moves, msgsErr, oneErr)
		}
		storage.Close()
	}
}
