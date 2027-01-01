package app

import (
	"slices"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/rules"
	"github.com/403-html/sheaf/internal/search"
	"github.com/403-html/sheaf/internal/store"
)

func (e *env) old(from, subj string, days int) {
	e.t.Helper()
	if err := e.srv.Deliver("private", demo.Mail{From: from, Subject: subj, At: time.Now().AddDate(0, 0, -days)}); err != nil {
		e.t.Fatal(err)
	}
}

// A rule by age moves only old mail.
func TestRuleByAge(t *testing.T) {
	env := setup(t, imap.CapMove)
	for i, days := range []int{40, 35, 31, 20, 5, 1} {
		env.old("news@shop.example", "Weekly newsletter issue "+string(rune('1'+i))+"0", days)
		env.old("digest@paper.example", "Monthly digest number "+string(rune('1'+i))+"0", days)
		env.old("anna@friend.example", "Weekly newsletter chat", days)
	}
	env.scan()
	state, _ := env.row(groups.Patterned)
	var shop, paper *groups.Row
	for _, first := range state.Rows {
		if first.Sender == "digest@paper.example" && first.Group == groups.Patterned {
			paper = first
		} else if first.Sender == "news@shop.example" && first.Group == groups.Patterned {
			shop = first
		}
	}
	if paper == nil || shop == nil {
		t.Fatal("no second pattern")
	}
	if err := env.st.SetRule(store.Rule{Sender: paper.Sender, Pattern: paper.Pattern, Action: "keep"}); err != nil {
		t.Fatal(err)
	}
	timed := rules.Timed{Sender: shop.Sender, Pattern: shop.Pattern, Days: 30}
	res, err := env.a.MakeTimed(timed)
	if err != nil || res.Archived != 3 || len(res.Errors) > 0 {
		t.Fatal(res, err)
	}
	env.count("private", "INBOX", 15)
	// The undone mails stay, also after the next scan.
	state, _ = env.a.State()
	if state.Batches[0].Automatic {
		t.Fatal("the user made this rule")
	}
	if back, lost, err := env.undo(state.Batches[0].ID); back != 3 || lost != 0 || err != nil {
		t.Fatal(back, lost, err)
	}
	if result := env.scan(); result.Archived != 0 {
		t.Fatal(result)
	}
	// A shorter time for one pattern replaces "keep".
	one := rules.Timed{Sender: paper.Sender, Pattern: paper.Pattern, Days: 14}
	if res, err = env.a.MakeTimed(one); err != nil || res.Archived != 4 {
		t.Fatal(res, err)
	}
	// Old mail that comes later moves at the scan.
	env.old("news@shop.example", "Weekly newsletter issue 80", 45)
	if result := env.scan(); result.Archived != 1 {
		t.Fatal(result)
	}
	for _, bad := range []rules.Timed{{Sender: shop.Sender, Pattern: shop.Pattern, Days: -1}, {Sender: "x@y.example", Pattern: "a", Days: 5}, {Sender: shop.Sender, Pattern: shop.Pattern, Days: 1, Account: 99}} {
		if _, err := env.a.MakeTimed(bad); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestReadAll(t *testing.T) {
	env := setup(t)
	env.send("work", "ci@build.example", "Build %d passed", 6)
	env.send("work", "Anna <anna@x.example>", "Lunch %d?", 1)
	env.scan()
	_, row := env.row(groups.Patterned)
	ids, err := env.a.ReadAll(search.Filter{Key: row.Key})
	if err != nil || len(ids) != 6 {
		t.Fatal(ids, err)
	}
	left := func() int {
		found, err := env.a.List(search.Filter{Unread: true, Limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		return found.Total
	}
	if left() != 1 {
		t.Fatal(left())
	}
	if again, err := env.a.ReadAll(search.Filter{Key: row.Key}); err != nil || len(again) != 0 {
		t.Fatal(again, err)
	}
	if err := env.a.SetFlag(ids, true, false); err != nil || left() != 7 {
		t.Fatal(err, left())
	}
	env.scan() // the server agrees
	if left() != 7 {
		t.Fatal(left())
	}
}

func TestRejoin(t *testing.T) {
	env := setup(t)
	if err := env.st.AddUnsub("work", "news@x.example"); err != nil {
		t.Fatal(err)
	}
	state, err := env.a.State()
	if err != nil || len(state.Left) != 1 || state.Left[0].Sender != "news@x.example" {
		t.Fatal(state.Left, err)
	}
	if _, err := env.step(Step{Do: "forget", Forget: rules.Forget{Left: &struct{ Kind, Sender string }{"work", "news@x.example"}}}); err != nil {
		t.Fatal(err)
	}
	if state, _ = env.a.State(); len(state.Left) != 0 {
		t.Fatal(state.Left)
	}
	if i := slices.IndexFunc(state.Builtins, func(rule rules.BuiltinRule) bool { return rule.Name == "Bank" }); len(state.Builtins[i].Terms.Domains) < 10 {
		t.Fatal(state.Builtins[i].Terms)
	}
}

// A spam rule moves the pattern at each scan. A mail that the user brings back stays.
func TestSpamRule(t *testing.T) {
	env := setup(t, imap.CapMove)
	env.send("work", "promo@shop.example", "Mega offer number %d", 6)
	env.scan()
	_, row := env.row(groups.Patterned)
	timed := rules.Timed{Sender: row.Sender, Pattern: row.Pattern, Spam: true}
	res, err := env.a.MakeTimed(timed)
	if err != nil || res.Spam != 6 || res.Archived != 0 || len(res.Errors) > 0 {
		t.Fatal(res, err)
	}
	env.count("work", "Spam", 6)
	env.send("work", "promo@shop.example", "Mega offer number 9%d", 2)
	if res := env.scan(); res.Spam != 2 {
		t.Fatal(res)
	}
	env.scan()
	found, err := env.a.List(search.Filter{Group: groups.Spam, Limit: 10})
	if err != nil || found.Total != 8 {
		t.Fatal(found.Total, err)
	}
	if res, err := env.move("toinbox", []int64{found.Items[0].ID}); err != nil || res.Restored != 1 {
		t.Fatal(res, err)
	}
	for range 2 {
		if res := env.scan(); res.Spam != 0 {
			t.Fatal("the mail must stay", res)
		}
	}
	env.count("work", "INBOX", 1)
	// "Delete always" takes the same mail from spam to the trash. The mail in the inbox stays.
	if res, err := env.a.MakeSweep(rules.SweepDraft{Field: "sender", Sender: " Promo@shop.example", Pattern: "**"}); err != nil || res.Deleted != 7 {
		t.Fatal(res, err)
	}
	env.send("work", "promo@shop.example", "Mega offer number 7%d", 3)
	env.scan()
	env.scan()
	env.count("work", "Spam", 0)
	env.count("work", "Trash", 10)
	env.count("work", "INBOX", 1)
}

// A newsletter has a new subject each time, so its mails make one row.
func TestOtherMail(t *testing.T) {
	env := setup(t, imap.CapMove)
	put := func(from, extra string, subjects ...string) {
		t.Helper()
		for _, text := range subjects {
			if err := env.srv.Deliver("work", demo.Mail{From: from, Subject: text, Extra: extra}); err != nil {
				t.Fatal(err)
			}
		}
	}
	const shop, header = "news@shop.example", "List-Unsubscribe: <https://shop.example/u>\r\n"
	put(shop, header, "Summer sale starts today", "Five games you will love", "A gift inside", "Your invoice from the shop",
		"Order 11 left our house", "Order 12 left our house", "Order 13 left our house")
	put("noreply@tool.example", "", "Welcome aboard", "We changed our terms", "Nice to see you")
	env.scan()
	find := func(group int, sender, pat string) *groups.Row {
		state, err := env.a.State()
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range state.Rows {
			if row.Group == group && row.Sender == sender && row.Pattern == pat {
				return row
			}
		}
		return nil
	}
	rest := find(groups.Patterned, shop, pattern.Others)
	if rest == nil || len(rest.Msgs) != 3 {
		t.Fatal(rest)
	}
	order := find(groups.Patterned, shop, "order * left our house")
	if order == nil || find(groups.Single, shop, "") == nil || find(groups.Leftover, "noreply@tool.example", "") == nil {
		t.Fatal("the orders, the invoice and the few plain mails have their own place")
	}
	// The rule takes only what the row shows, also after a rule for the orders.
	if err := env.st.SetRule(store.Rule{Sender: shop, Pattern: order.Pattern, Action: "archive"}); err != nil {
		t.Fatal(err)
	}
	if err := env.st.SetRule(store.Rule{Sender: shop, Pattern: pattern.Others, Action: "keep"}); err != nil {
		t.Fatal(err)
	}
	if res, err := env.a.MakeTimed(rules.Timed{Sender: shop, Pattern: pattern.Others}); err != nil || res.Archived != 3 {
		t.Fatal(res, err)
	}
	put(shop, header, "One lonely new offer", "Order 14 left our house", "Your password for the shop")
	if res := env.scan(); res.Archived != 5 {
		t.Fatal(res)
	}
	if rules, _ := env.st.Rules(); len(rules) != 2 {
		t.Fatal("both rules stay", rules)
	}
	env.count("work", "INBOX", 5) // the invoice, the password, and the tool
}

// "Spam always" for a sender takes all groups and all words, but no security mail.
func TestBan(t *testing.T) {
	env := setup(t, imap.CapMove)
	from := "Gifts <info@gifts.example>"
	env.send("work", from, "Mega offer number %d", 4)
	for _, text := range []string{"Payment failed, act now", "Invoice for you", "Your login code is 123456"} {
		env.send("work", from, text+"%.0d", 1)
	}
	env.send("work", "Anna <anna@people.example>", "Hello %d", 2)
	env.scan()
	preview, err := env.a.PreviewPattern("info@gifts.example", "", "**", 0)
	if err != nil || preview.Total != 7 || preview.Spam != 6 || preview.Count >= preview.Spam || len(preview.Stay) == 0 {
		t.Fatal(preview, err)
	}
	if _, err := env.a.MakeTimed(rules.Timed{Sender: "work", Pattern: "**", Spam: true}); err == nil {
		t.Fatal("the own address must not go to spam")
	}
	for sender, count := range map[string]int{"info@gifts.example": 6, "anna@people.example": 2} {
		if res, err := env.a.MakeTimed(rules.Timed{Sender: sender, Pattern: "**", Spam: true}); err != nil || res.Spam != count {
			t.Fatal(sender, res, err)
		}
	}
	env.count("work", "INBOX", 1)
	env.send("work", from, "Payment %d is late", 1)
	if res := env.scan(); res.Spam != 1 {
		t.Fatal(res)
	}
	// A protected group wins over the rule.
	if err := env.a.SetBuiltin("Bank", classify.Builtin{Also: []string{"info@gifts.example"}}); err != nil {
		t.Fatal(err)
	}
	env.send("work", from, "Payment %d is late again", 1)
	if res := env.scan(); res.Spam != 0 {
		t.Fatal(res)
	}
	if onePreview, err := env.a.PreviewPattern("info@gifts.example", "", "**", 0); err != nil || onePreview.Spam != 0 {
		t.Fatal(onePreview, err)
	}
}
