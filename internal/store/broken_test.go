package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func oldFile(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(text); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOpenBroken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	if err := os.WriteFile(path, []byte("this is a text and no database, and it is long enough"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{path, oldFile(t, "CREATE VIEW messages AS SELECT 1 AS id")} {
		if storage, err := Open(bad); err == nil {
			storage.Close()
			t.Error("this is no mail store", bad)
		}
	}
}

// Version 2 decoded the names of the senders. Only mails with a raw name are read again.
func TestUpgradeNames(t *testing.T) {
	path := oldFile(t, schema+`
	 INSERT INTO accounts(name,kind,host,port,security,username) VALUES('a','work','h',993,'tls','u');
	 INSERT INTO messages(account_id,uidvalidity,uid,message_id,from_name,from_addr,many_from,subject,date,flagged,auto,list_unsub,list_post,dmarc_fail)
	  VALUES(1,1,1,'one','=?utf-8?q?A?=','a@b.c',0,'s',1,0,'',0,0,0),(1,1,2,'two','Ben','b@b.c',0,'s',1,0,'',0,0,0);
	 PRAGMA user_version=1;`)
	storage, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer storage.Close()
	if msgs, err := storage.Messages(Inbox); err != nil || len(msgs) != 1 || msgs[0].FromName != "Ben" {
		t.Error(msgs, err)
	}
}
