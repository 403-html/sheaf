package app

import (
	"slices"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/moves"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/rules"
	"github.com/403-html/sheaf/internal/store"
)

// Mail that looks like a bank stays in the normal groups, but a wide rule does not take it.
func TestLock(t *testing.T) {
	const from = "Bank <info@mbank.pl>"
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", from, "Statement number %d is ready", 4)
	env.scan()
	_, row := env.row(groups.Patterned)
	if row.Locked != 4 || !slices.Equal(row.Locks, []string{"Bank"}) || !slices.Equal(row.LockedBy, []string{"mbank.pl"}) {
		t.Fatal(row.Locked, row.Locks, row.LockedBy)
	}
	// A rule for the whole sender, or for the pattern waits for the user.
	for _, rule := range []store.Rule{{Sender: "info@mbank.pl", Pattern: pattern.Rest, Action: "archive"}, {Sender: "info@mbank.pl", Pattern: row.Pattern, Action: "after:0"},
		{Sender: "info@mbank.pl", Pattern: row.Pattern, Action: "archive"}, {Sender: "info@mbank.pl", Pattern: row.Pattern, Action: "spam"}} {
		if err := env.st.SetRule(rule); err != nil {
			t.Fatal(err)
		}
		if res := env.scan(); res.Archived+res.Spam != 0 {
			t.Fatal(rule, res)
		}
	}
	rules, _ := env.st.Rules()
	for _, rule := range rules {
		if err := env.a.DeleteRule(rule.ID); err != nil {
			t.Fatal(err)
		}
	}
	// The switch of the group puts such mail in it.
	if err := env.a.SetBuiltin("Bank", classify.Builtin{Auto: true}); err != nil {
		t.Fatal(err)
	}
	if _, oneRow := env.row(groups.Protected); oneRow.Counts[1] != 4 || oneRow.Reasons[0] != "Bank" {
		t.Fatal(*oneRow)
	}
	if err := env.a.ResetBuiltin("Bank"); err != nil {
		t.Fatal(err)
	}
	// A click on the row is a choice. It opens the lock for this sender.
	state, row := env.row(groups.Patterned)
	if res, err := env.a.Decide(moves.Request{Rev: state.Rev, Key: row.Key, Account: 1, Action: "always", Seen: 0}); err != nil || res.Archived != 4 || res.Locked != 0 {
		t.Fatal(res, err)
	}
	if policy, _ := env.st.Policy(); !slices.Equal(policy["Bank"].Except, []string{"info@mbank.pl"}) {
		t.Fatal(policy)
	}
	env.send("work", from, "Statement number 9%d is ready", 1)
	if res := env.scan(); res.Archived != 1 {
		t.Fatal(res)
	}
}

// The row "all other mail of a sender" moves to a group, and its rule can change.
func TestOthersToGroup(t *testing.T) {
	const from, addr = "PKO <noreply@pkobp.pl>", "noreply@pkobp.pl"
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	for _, text := range []string{"Nowa oferta", "Zmiany w aplikacji od wtorku", "Konkurs dla klientów", "Poznaj kartę wirtualną", "Lato z nami", "Twój doradca radzi", "Bezpieczne zakupy w sieci", "Wygodne przelewy", "Kredyt na mieszkanie", "Nowy oddział w mieście", "Odbierz premię"} {
		if err := env.srv.Deliver("work", demo.Mail{From: from, Subject: text}); err != nil {
			t.Fatal(err)
		}
	}
	env.scan()
	_, row := env.row(groups.Patterned)
	if row.Pattern != pattern.Others {
		t.Fatal(row.Pattern)
	}
	if err := env.st.SetRule(store.Rule{Sender: addr, Pattern: pattern.Others, Action: "archive"}); err != nil {
		t.Fatal(err)
	}
	ruleList, _ := env.st.Rules()
	if view, err := env.a.PreviewEdit(rules.RuleEdit{ID: ruleList[0].ID, Pattern: pattern.Others, Action: "after:30"}); err != nil || view.Pattern != pattern.Others {
		t.Fatal(view, err)
	}
	if err := env.a.SetPatternGroup(addr, row.Pattern, "Bank"); err != nil {
		t.Fatal(err)
	}
	if _, oneRow := env.row(groups.Protected); oneRow.Counts[1] != 11 || oneRow.Reasons[0] != "Bank" {
		t.Fatal(*oneRow)
	}
	if err := env.a.SetGroup(addr, "Patterns"); err != nil {
		t.Fatal(err)
	}
	env.row(groups.Patterned)
}

// One click on a mixed row does not take a login code.
func TestCodeInRow(t *testing.T) {
	const from = "Shop <noreply@shop.example>"
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", from, "Your login code is 12345%d", 1)
	env.send("work", from, "Welcome to the shop, part %d", 1)
	env.scan()
	state, row := env.row(groups.Leftover)
	if res, err := env.a.Decide(moves.Request{Rev: state.Rev, Key: row.Key, Account: 0, Action: "once", Seen: 0}); err != nil || res.Archived != 1 || res.Locked != 1 {
		t.Fatal(res, err)
	}
	state, row = env.row(groups.Single)
	if res, err := env.a.Decide(moves.Request{Rev: state.Rev, Key: row.Key, Account: 0, Action: "once", Seen: 0}); err != nil || res.Archived != 1 {
		t.Fatal(res, err)
	}
}
