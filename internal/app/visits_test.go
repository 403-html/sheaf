package app

import (
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/demo"
)

func TestFresh(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", bot, "Report number %d is ready", 3)
	env.scan()
	count := func() (oneCount int) {
		t.Helper()
		state, err := env.a.State()
		if err != nil {
			t.Fatal(err)
		}
		for _, counts := range state.Fresh {
			oneCount += counts[1]
		}
		return oneCount
	}
	if oneCount := count(); oneCount != 0 {
		t.Fatal("the first look has no new mail", oneCount)
	}
	env.send("work", bot, "Report number 1%d is ready", 2)
	// Old mail that comes back is not new.
	if err := env.srv.Deliver("work", demo.Mail{From: bot, Subject: "Report number 99 is ready", At: time.Now().AddDate(0, 0, -30)}); err != nil {
		t.Fatal(err)
	}
	env.scan()
	if oneCount := count(); oneCount != 2 {
		t.Fatal(oneCount)
	}
	oneState, _ := env.a.State()
	if err := env.a.Visit([]string{"6@1", "3@2"}, oneState.Newest); err != nil || count() != 2 {
		t.Fatal("another group", err)
	}
	if err := env.a.Visit([]string{"3@1"}, oneState.Newest); err != nil || count() != 0 {
		t.Fatal(err)
	}
	env.send("work", bot, "Report number 2%d is ready", 1)
	env.scan()
	if oneCount := count(); oneCount != 1 {
		t.Fatal(oneCount)
	}
	for _, bad := range []string{"7@1", "base", "2/a b@1"} {
		if env.a.Visit([]string{bad}, 1) == nil {
			t.Error(bad)
		}
	}
}
