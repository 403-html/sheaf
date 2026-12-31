package app

import (
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/demo"
)

func TestFresh(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.send("work", bot, "Report number %d is ready", 3)
	e.scan()
	count := func() (n int) {
		t.Helper()
		s, err := e.a.State()
		if err != nil {
			t.Fatal(err)
		}
		for _, by := range s.Fresh {
			n += by[1]
		}
		return n
	}
	if n := count(); n != 0 {
		t.Fatal("the first look has no new mail", n)
	}
	e.send("work", bot, "Report number 1%d is ready", 2)
	// Old mail that comes back is not new.
	if err := e.srv.Deliver("work", demo.Mail{From: bot, Subject: "Report number 99 is ready", At: time.Now().AddDate(0, 0, -30)}); err != nil {
		t.Fatal(err)
	}
	e.scan()
	if n := count(); n != 2 {
		t.Fatal(n)
	}
	s, _ := e.a.State()
	if err := e.a.Visit([]string{"6@1", "3@2"}, s.Newest); err != nil || count() != 2 {
		t.Fatal("another group", err)
	}
	if err := e.a.Visit([]string{"3@1"}, s.Newest); err != nil || count() != 0 {
		t.Fatal(err)
	}
	e.send("work", bot, "Report number 2%d is ready", 1)
	e.scan()
	if n := count(); n != 1 {
		t.Fatal(n)
	}
	for _, bad := range []string{"7@1", "base", "2/a b@1"} {
		if e.a.Visit([]string{bad}, 1) == nil {
			t.Error(bad)
		}
	}
}
