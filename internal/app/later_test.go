package app

import (
	"slices"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/store"
)

func (e *env) old(user, from, subj string, days int) {
	e.t.Helper()
	if err := e.srv.Deliver(user, demo.Mail{From: from, Subject: subj, At: time.Now().AddDate(0, 0, -days)}); err != nil {
		e.t.Fatal(err)
	}
}

// A rule by age moves only old mail.
func TestRuleByAge(t *testing.T) {
	e := setup(t, imap.CapMove)
	for i, days := range []int{40, 35, 31, 20, 5, 1} {
		e.old("private", "news@shop.example", "Weekly newsletter issue "+string(rune('1'+i))+"0", days)
		e.old("private", "digest@paper.example", "Monthly digest number "+string(rune('1'+i))+"0", days)
		e.old("private", "anna@friend.example", "Weekly newsletter chat", days)
	}
	e.scan()
	s, _ := e.row(Patterned)
	var shop, paper *Row
	for _, x := range s.Rows {
		if x.Sender == "digest@paper.example" && x.Group == Patterned {
			paper = x
		} else if x.Sender == "news@shop.example" && x.Group == Patterned {
			shop = x
		}
	}
	if paper == nil || shop == nil {
		t.Fatal("no second pattern")
	}
	if err := e.st.SetRule(store.Rule{Sender: paper.Sender, Pattern: paper.Pattern, Action: "keep"}); err != nil {
		t.Fatal(err)
	}
	q := Timed{Sender: shop.Sender, Pattern: shop.Pattern, Days: 30}
	res, err := e.a.MakeTimed(q)
	if err != nil || res.Archived != 3 || len(res.Errors) > 0 {
		t.Fatal(res, err)
	}
	e.count("private", "INBOX", 15)
	// The undone mails stay, also after the next scan.
	s, _ = e.a.State()
	if s.Batches[0].Automatic {
		t.Fatal("the user made this rule")
	}
	if back, lost, err := e.a.Undo(s.Batches[0].ID); back != 3 || lost != 0 || err != nil {
		t.Fatal(back, lost, err)
	}
	if r := e.scan(); r.Archived != 0 {
		t.Fatal(r)
	}
	// A shorter time for one pattern replaces "keep".
	one := Timed{Sender: paper.Sender, Pattern: paper.Pattern, Days: 14}
	if res, err = e.a.MakeTimed(one); err != nil || res.Archived != 4 {
		t.Fatal(res, err)
	}
	// Old mail that comes later moves at the scan.
	e.old("private", "news@shop.example", "Weekly newsletter issue 80", 45)
	if r := e.scan(); r.Archived != 1 {
		t.Fatal(r)
	}
	for _, bad := range []Timed{{Sender: shop.Sender, Pattern: shop.Pattern, Days: -1}, {Sender: "x@y.example", Pattern: "a", Days: 5}, {Sender: shop.Sender, Pattern: shop.Pattern, Days: 1, Account: 99}} {
		if _, err := e.a.MakeTimed(bad); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestReadAll(t *testing.T) {
	e := setup(t)
	e.send("work", "ci@build.example", "Build %d passed", 6)
	e.send("work", "Anna <anna@x.example>", "Lunch %d?", 1)
	e.scan()
	_, r := e.row(Patterned)
	ids, err := e.a.ReadAll(Filter{Key: r.Key})
	if err != nil || len(ids) != 6 {
		t.Fatal(ids, err)
	}
	left := func() int {
		p, err := e.a.List(Filter{Unread: true, Limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		return p.Total
	}
	if left() != 1 {
		t.Fatal(left())
	}
	if again, err := e.a.ReadAll(Filter{Key: r.Key}); err != nil || len(again) != 0 {
		t.Fatal(again, err)
	}
	if err := e.a.SetFlag(ids, true, false); err != nil || left() != 7 {
		t.Fatal(err, left())
	}
	e.scan() // the server agrees
	if left() != 7 {
		t.Fatal(left())
	}
}

func TestRejoin(t *testing.T) {
	e := setup(t)
	if err := e.st.AddUnsub("work", "news@x.example"); err != nil {
		t.Fatal(err)
	}
	s, err := e.a.State()
	if err != nil || len(s.Left) != 1 || s.Left[0].Sender != "news@x.example" {
		t.Fatal(s.Left, err)
	}
	if err := e.a.Rejoin("work", "news@x.example"); err != nil {
		t.Fatal(err)
	}
	if s, _ = e.a.State(); len(s.Left) != 0 {
		t.Fatal(s.Left)
	}
	if i := slices.IndexFunc(s.Builtins, func(b BuiltinRule) bool { return b.Name == "Bank" }); len(s.Builtins[i].Terms.Domains) < 10 {
		t.Fatal(s.Builtins[i].Terms)
	}
}

// A spam rule moves the pattern at each scan. A mail that the user brings back stays.
func TestSpamRule(t *testing.T) {
	e := setup(t, imap.CapMove)
	e.send("work", "promo@shop.example", "Mega offer number %d", 6)
	e.scan()
	_, r := e.row(Patterned)
	q := Timed{Sender: r.Sender, Pattern: r.Pattern, Spam: true}
	res, err := e.a.MakeTimed(q)
	if err != nil || res.Spam != 6 || res.Archived != 0 || len(res.Errors) > 0 {
		t.Fatal(res, err)
	}
	e.count("work", "Spam", 6)
	e.send("work", "promo@shop.example", "Mega offer number 9%d", 2)
	if res := e.scan(); res.Spam != 2 {
		t.Fatal(res)
	}
	e.scan()
	p, err := e.a.List(Filter{Group: Spam, Limit: 10})
	if err != nil || p.Total != 8 {
		t.Fatal(p.Total, err)
	}
	if res, err := e.a.ToInbox([]int64{p.Items[0].ID}); err != nil || res.Restored != 1 {
		t.Fatal(res, err)
	}
	for range 2 {
		if res := e.scan(); res.Spam != 0 {
			t.Fatal("the mail must stay", res)
		}
	}
	e.count("work", "INBOX", 1)
	// "Delete always" takes the same mail from spam to the trash. The mail in the inbox stays.
	if res, err := e.a.MakeSweep(SweepDraft{Field: "sender", Sender: " Promo@shop.example", Pattern: "**"}); err != nil || res.Deleted != 7 {
		t.Fatal(res, err)
	}
	e.send("work", "promo@shop.example", "Mega offer number 7%d", 3)
	e.scan()
	e.scan()
	e.count("work", "Spam", 0)
	e.count("work", "Trash", 10)
	e.count("work", "INBOX", 1)
}

// A newsletter has a new subject each time, so its mails make one row.
func TestOtherMail(t *testing.T) {
	e := setup(t, imap.CapMove)
	put := func(from, extra string, subjects ...string) {
		t.Helper()
		for _, s := range subjects {
			if err := e.srv.Deliver("work", demo.Mail{From: from, Subject: s, Extra: extra}); err != nil {
				t.Fatal(err)
			}
		}
	}
	const shop, un = "news@shop.example", "List-Unsubscribe: <https://shop.example/u>\r\n"
	put(shop, un, "Summer sale starts today", "Five games you will love", "A gift inside", "Your invoice from the shop",
		"Order 11 left our house", "Order 12 left our house", "Order 13 left our house")
	put("noreply@tool.example", "", "Welcome aboard", "We changed our terms", "Nice to see you")
	e.scan()
	find := func(group int, sender, pat string) *Row {
		s, err := e.a.State()
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range s.Rows {
			if r.Group == group && r.Sender == sender && r.Pattern == pat {
				return r
			}
		}
		return nil
	}
	rest := find(Patterned, shop, pattern.Others)
	if rest == nil || len(rest.msgs) != 3 {
		t.Fatal(rest)
	}
	order := find(Patterned, shop, "order * left our house")
	if order == nil || find(Single, shop, "") == nil || find(Leftover, "noreply@tool.example", "") == nil {
		t.Fatal("the orders, the invoice and the few plain mails have their own place")
	}
	// The rule takes only what the row shows, also after a rule for the orders.
	if err := e.st.SetRule(store.Rule{Sender: shop, Pattern: order.Pattern, Action: "archive"}); err != nil {
		t.Fatal(err)
	}
	if err := e.st.SetRule(store.Rule{Sender: shop, Pattern: pattern.Others, Action: "keep"}); err != nil {
		t.Fatal(err)
	}
	if res, err := e.a.MakeTimed(Timed{Sender: shop, Pattern: pattern.Others}); err != nil || res.Archived != 3 {
		t.Fatal(res, err)
	}
	put(shop, un, "One lonely new offer", "Order 14 left our house", "Your password for the shop")
	if res := e.scan(); res.Archived != 5 {
		t.Fatal(res)
	}
	if rules, _ := e.st.Rules(); len(rules) != 2 {
		t.Fatal("both rules stay", rules)
	}
	e.count("work", "INBOX", 5) // the invoice, the password, and the tool
}

// "Spam always" for a sender takes all groups and all words, but no security mail.
func TestBan(t *testing.T) {
	e := setup(t, imap.CapMove)
	from := "Gifts <info@gifts.example>"
	e.send("work", from, "Mega offer number %d", 4)
	for _, s := range []string{"Payment failed, act now", "Invoice for you", "Your login code is 123456"} {
		e.send("work", from, s+"%.0d", 1)
	}
	e.send("work", "Anna <anna@people.example>", "Hello %d", 2)
	e.scan()
	p, err := e.a.PreviewPattern("info@gifts.example", "", "**", 0)
	if err != nil || p.Total != 7 || p.Spam != 6 || p.Count >= p.Spam || len(p.Stay) == 0 {
		t.Fatal(p, err)
	}
	if _, err := e.a.MakeTimed(Timed{Sender: "work", Pattern: "**", Spam: true}); err == nil {
		t.Fatal("the own address must not go to spam")
	}
	for sender, n := range map[string]int{"info@gifts.example": 6, "anna@people.example": 2} {
		if res, err := e.a.MakeTimed(Timed{Sender: sender, Pattern: "**", Spam: true}); err != nil || res.Spam != n {
			t.Fatal(sender, res, err)
		}
	}
	e.count("work", "INBOX", 1)
	e.send("work", from, "Payment %d is late", 1)
	if res := e.scan(); res.Spam != 1 {
		t.Fatal(res)
	}
	// A protected group wins over the rule.
	if err := e.a.SetBuiltin("Bank", classify.Builtin{Also: []string{"info@gifts.example"}}); err != nil {
		t.Fatal(err)
	}
	e.send("work", from, "Payment %d is late again", 1)
	if res := e.scan(); res.Spam != 0 {
		t.Fatal(res)
	}
	if p, err := e.a.PreviewPattern("info@gifts.example", "", "**", 0); err != nil || p.Spam != 0 {
		t.Fatal(p, err)
	}
}
