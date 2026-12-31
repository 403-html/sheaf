package app

import (
	"slices"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/store"
)

// Mail that looks like a bank stays in the normal groups, but a wide rule does not take it.
func TestLock(t *testing.T) {
	const from = "Bank <info@mbank.pl>"
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.send("work", from, "Statement number %d is ready", 4)
	e.scan()
	_, r := e.row(Patterned)
	if r.Locked != 4 || !slices.Equal(r.Locks, []string{"Bank"}) || !slices.Equal(r.LockedBy, []string{"mbank.pl"}) {
		t.Fatal(r.Locked, r.Locks, r.LockedBy)
	}
	// A rule for the whole sender, or for the pattern waits for the user.
	for _, ru := range []store.Rule{{Sender: "info@mbank.pl", Pattern: pattern.Rest, Action: "archive"}, {Sender: "info@mbank.pl", Pattern: r.Pattern, Action: "after:0"},
		{Sender: "info@mbank.pl", Pattern: r.Pattern, Action: "archive"}, {Sender: "info@mbank.pl", Pattern: r.Pattern, Action: "spam"}} {
		if err := e.st.SetRule(ru); err != nil {
			t.Fatal(err)
		}
		if res := e.scan(); res.Archived+res.Spam != 0 {
			t.Fatal(ru, res)
		}
	}
	rules, _ := e.st.Rules()
	for _, ru := range rules {
		if err := e.a.DeleteRule(ru.ID); err != nil {
			t.Fatal(err)
		}
	}
	// The switch of the group puts such mail in it.
	if err := e.a.SetBuiltin("Bank", classify.Builtin{Auto: true}); err != nil {
		t.Fatal(err)
	}
	if _, r := e.row(Protected); r.Counts[1] != 4 || r.Reasons[0] != "Bank" {
		t.Fatal(*r)
	}
	if err := e.a.ResetBuiltin("Bank"); err != nil {
		t.Fatal(err)
	}
	// A click on the row is a choice. It opens the lock for this sender.
	s, r := e.row(Patterned)
	if res, err := e.a.Decide(Request{s.Rev, r.Key, 1, "always"}); err != nil || res.Archived != 4 || res.Locked != 0 {
		t.Fatal(res, err)
	}
	if p, _ := e.st.Policy(); !slices.Equal(p["Bank"].Except, []string{"info@mbank.pl"}) {
		t.Fatal(p)
	}
	e.send("work", from, "Statement number 9%d is ready", 1)
	if res := e.scan(); res.Archived != 1 {
		t.Fatal(res)
	}
}

// The row "all other mail of a sender" moves to a group, and its rule can change.
func TestOthersToGroup(t *testing.T) {
	const from, addr = "PKO <noreply@pkobp.pl>", "noreply@pkobp.pl"
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	for _, s := range []string{"Nowa oferta", "Zmiany w aplikacji od wtorku", "Konkurs dla klientów", "Poznaj kartę wirtualną", "Lato z nami", "Twój doradca radzi", "Bezpieczne zakupy w sieci", "Wygodne przelewy", "Kredyt na mieszkanie", "Nowy oddział w mieście", "Odbierz premię"} {
		if err := e.srv.Deliver("work", demo.Mail{From: from, Subject: s}); err != nil {
			t.Fatal(err)
		}
	}
	e.scan()
	_, r := e.row(Patterned)
	if r.Pattern != pattern.Others {
		t.Fatal(r.Pattern)
	}
	if err := e.st.SetRule(store.Rule{Sender: addr, Pattern: pattern.Others, Action: "archive"}); err != nil {
		t.Fatal(err)
	}
	rules, _ := e.st.Rules()
	if x, err := e.a.edited(RuleEdit{ID: rules[0].ID, Pattern: pattern.Others, Action: "after:30"}); err != nil || x.Pattern != pattern.Others {
		t.Fatal(x, err)
	}
	if err := e.a.SetPatternGroup(addr, r.Pattern, "Bank"); err != nil {
		t.Fatal(err)
	}
	if _, r := e.row(Protected); r.Counts[1] != 11 || r.Reasons[0] != "Bank" {
		t.Fatal(*r)
	}
	if err := e.a.SetGroup(addr, "Patterns"); err != nil {
		t.Fatal(err)
	}
	e.row(Patterned)
}

// One click on a mixed row does not take a login code.
func TestCodeInRow(t *testing.T) {
	const from = "Shop <noreply@shop.example>"
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.send("work", from, "Your login code is 12345%d", 1)
	e.send("work", from, "Welcome to the shop, part %d", 1)
	e.scan()
	s, r := e.row(Leftover)
	if res, err := e.a.Decide(Request{s.Rev, r.Key, 0, "once"}); err != nil || res.Archived != 1 || res.Locked != 1 {
		t.Fatal(res, err)
	}
	s, r = e.row(Single)
	if res, err := e.a.Decide(Request{s.Rev, r.Key, 0, "once"}); err != nil || res.Archived != 1 {
		t.Fatal(res, err)
	}
}
