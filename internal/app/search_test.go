package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/403-html/sheaf/internal/demo"
)

func TestSearchRank(t *testing.T) {
	wanted := want("  PayPal ")
	for want, words := range []text{
		textOf("PayPal", "", "", "x", ""), textOf("", "service@paypal.pl", "", "PayPal", ""), textOf("Paypalace", "", "", "x", ""),
		textOf("A", "", "", "PAYPAL", ""), textOf("A", "", "", "Your PayPal bill", ""), textOf("A", "", "", "Your PayPalace", ""),
		textOf("MyPaypal", "", "", "x", ""), textOf("A", "", "", "MyPaypal", ""), {}, {}, textOf("A", "", "", "x", "Paypal"),
	} {
		if got := wanted.rank(words); words.all != "" && got != want {
			t.Error(want, got, words.all)
		}
	}
	two := want("order shop")
	if first, second, number := two.rank(textOf("Shop", "", "", "Order 5", "")), two.rank(textOf("Bookshop", "", "", "Reorder", "")), two.rank(textOf("Shop", "", "", "Hi", "")); first != 8 || second != 9 || number != -1 {
		t.Error(first, second, number)
	}
	if want("ksiazki").rank(textOf("", "", "", "KSIĄŻKI", "")) != 3 {
		t.Error("case and accents do not count")
	}
}

func TestSearchInside(t *testing.T) {
	env := setup(t)
	for i, mail := range []demo.Mail{{From: "A <a@x.example>", Subject: "One", Body: "\r\nThe zebra runs"}, {From: "B <b@x.example>", Subject: "Two", Extra: "X-Note: zebra\r\n", Body: "\r\nHi"}, {From: "Zebra <z@x.example>", Subject: "Three", Body: "\r\nzebra"}} {
		mail.At = time.Now().Add(time.Duration(i-10) * time.Hour)
		if err := env.srv.Deliver("work", mail); err != nil {
			t.Fatal(err)
		}
	}
	env.scan()
	found, err := env.a.Inside(t.Context(), Filter{Query: "ZEBRA"})
	if err != nil || found.Total != 2 || found.Items[0].Subject != "One" || found.Items[0].Hit != "text" || found.Items[1].Subject != "Two" || found.Items[1].Hit != "head" {
		t.Error(found, err)
	}
	if found, _ = env.a.Inside(t.Context(), Filter{Query: "zebra", Account: 2}); found.Total != 0 {
		t.Error("other account", found.Total)
	}
}

func TestSearchNear(t *testing.T) {
	mail := textOf("PayPal", "no-reply@github.com", "", "Faktura za GitHub Actions", "")
	for query, ok := range map[string]bool{"pypl": true, "papyal": true, "paypel": true, "fktura": true, "faktrua": true, "gitact": true, "gthb": true, "pypl faktura": true,
		"zzzz": false, "xaypql": false, "pypl zzzz": false, "invoice": false, "fra": false} {
		if got := want(query).near(mail, map[string]bool{}); got >= 0 != ok {
			t.Error(query, got)
		}
	}
	lit := map[string]bool{}
	want("pypl").near(mail, lit)
	if !lit["paypal"] || len(lit) != 1 {
		t.Error(lit)
	}
}

// Exact mails come first, and the newest of them on top. Similar mails never mix with them.
func TestSearchOrder(t *testing.T) {
	env := setup(t)
	for i, text := range []string{"Report", "Reporting line", "My report 1", "My report 2", "Preport", "Rpeort"} {
		if err := env.srv.Deliver("work", demo.Mail{From: fmt.Sprintf("P%d <p%d@x.example>", i, i), Subject: text, At: time.Now().Add(time.Duration(i-10) * time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	env.scan()
	subjects := func(items []*Item) (out string) {
		for _, item := range items {
			out += item.Subject + "|"
		}
		return
	}
	found, err := env.a.List(Filter{Query: "REPORT", Limit: 9, Near: true})
	if err != nil || found.Total != 5 || found.Near || !strings.HasPrefix(subjects(found.Items), "Report|My report 2|My report 1|") || !strings.HasSuffix(subjects(found.Items), "Reporting line|Preport|") {
		t.Error(found.Total, found.Near, subjects(found.Items), err)
	}
	found, _ = env.a.List(Filter{Query: "reporting", Limit: 9, Near: true})
	if found.Total != 1 || found.Near {
		t.Error(found.Total, subjects(found.Items), subjects(found.Similar))
	}
	found, _ = env.a.List(Filter{Query: "rpeort", Limit: 9, Near: true})
	if found.Total != 1 || found.Near || len(found.Similar) != 4 || !strings.Contains(subjects(found.Similar), "Report|") {
		t.Error(found.Total, subjects(found.Similar))
	}
	found, _ = env.a.List(Filter{Query: "reprot", Limit: 9, Near: true})
	if found.Total == 0 || !found.Near || len(found.Lit) == 0 || len(found.Keys) == 0 {
		t.Error(found.Total, found.Near, found.Lit)
	}
	// An action on all found mails uses only exact matches.
	if found, _ = env.a.List(Filter{Query: "reprot", Limit: 9}); found.Total != 0 {
		t.Error("similar without Near", found.Total)
	}
	if found, _ = env.a.List(Filter{Query: "report", Limit: 9, Sort: "date"}); found.Total != 5 {
		t.Error(found.Total)
	}
}

func TestSearchFast(t *testing.T) {
	var all []text
	for i := range 20000 {
		all = append(all, textOf(fmt.Sprint("Sender ", i%900), fmt.Sprintf("news%d@shop%d.example", i%900, i%700), "", fmt.Sprint("Your order number ", i, " is on its way today"), ""))
	}
	// The best of five: a busy computer makes one measurement too long.
	best := time.Hour
	for range 5 {
		now, wanted, lit := time.Now(), want("ordre numbr"), map[string]bool{}
		for _, words := range all {
			if wanted.rank(words) < 0 {
				wanted.near(words, lit)
			}
		}
		best = min(best, time.Since(now))
	}
	if best > time.Second {
		t.Error("too slow:", best)
	}
}
