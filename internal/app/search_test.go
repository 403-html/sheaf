package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/403-html/sheaf/internal/demo"
)

func TestSearchRank(t *testing.T) {
	w := want("  PayPal ")
	for want, x := range []text{
		textOf("PayPal", "", "", "x", ""), textOf("", "service@paypal.pl", "", "PayPal", ""), textOf("Paypalace", "", "", "x", ""),
		textOf("A", "", "", "PAYPAL", ""), textOf("A", "", "", "Your PayPal bill", ""), textOf("A", "", "", "Your PayPalace", ""),
		textOf("MyPaypal", "", "", "x", ""), textOf("A", "", "", "MyPaypal", ""), {}, {}, textOf("A", "", "", "x", "Paypal"),
	} {
		if got := w.rank(x); x.all != "" && got != want {
			t.Error(want, got, x.all)
		}
	}
	two := want("order shop")
	if a, b, c := two.rank(textOf("Shop", "", "", "Order 5", "")), two.rank(textOf("Bookshop", "", "", "Reorder", "")), two.rank(textOf("Shop", "", "", "Hi", "")); a != 8 || b != 9 || c != -1 {
		t.Error(a, b, c)
	}
	if want("ksiazki").rank(textOf("", "", "", "KSIĄŻKI", "")) != 3 {
		t.Error("case and accents do not count")
	}
}

func TestSearchInside(t *testing.T) {
	e := setup(t)
	for i, m := range []demo.Mail{{From: "A <a@x.example>", Subject: "One", Body: "\r\nThe zebra runs"}, {From: "B <b@x.example>", Subject: "Two", Extra: "X-Note: zebra\r\n", Body: "\r\nHi"}, {From: "Zebra <z@x.example>", Subject: "Three", Body: "\r\nzebra"}} {
		m.At = time.Now().Add(time.Duration(i-10) * time.Hour)
		if err := e.srv.Deliver("work", m); err != nil {
			t.Fatal(err)
		}
	}
	e.scan()
	p, err := e.a.Inside(t.Context(), Filter{Query: "ZEBRA"})
	if err != nil || p.Total != 2 || p.Items[0].Subject != "One" || p.Items[0].Hit != "text" || p.Items[1].Subject != "Two" || p.Items[1].Hit != "head" {
		t.Error(p, err)
	}
	if p, _ = e.a.Inside(t.Context(), Filter{Query: "zebra", Account: 2}); p.Total != 0 {
		t.Error("other account", p.Total)
	}
}

func TestSearchNear(t *testing.T) {
	mail := textOf("PayPal", "no-reply@github.com", "", "Faktura za GitHub Actions", "")
	for q, ok := range map[string]bool{"pypl": true, "papyal": true, "paypel": true, "fktura": true, "faktrua": true, "gitact": true, "gthb": true, "pypl faktura": true,
		"zzzz": false, "xaypql": false, "pypl zzzz": false, "invoice": false, "fra": false} {
		if got := want(q).near(mail, map[string]bool{}); got >= 0 != ok {
			t.Error(q, got)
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
	e := setup(t)
	for i, s := range []string{"Report", "Reporting line", "My report 1", "My report 2", "Preport", "Rpeort"} {
		if err := e.srv.Deliver("work", demo.Mail{From: fmt.Sprintf("P%d <p%d@x.example>", i, i), Subject: s, At: time.Now().Add(time.Duration(i-10) * time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	e.scan()
	subjects := func(l []*Item) (out string) {
		for _, it := range l {
			out += it.Subject + "|"
		}
		return
	}
	p, err := e.a.List(Filter{Query: "REPORT", Limit: 9, Near: true})
	if err != nil || p.Total != 5 || p.Near || !strings.HasPrefix(subjects(p.Items), "Report|My report 2|My report 1|") || !strings.HasSuffix(subjects(p.Items), "Reporting line|Preport|") {
		t.Error(p.Total, p.Near, subjects(p.Items), err)
	}
	p, _ = e.a.List(Filter{Query: "reporting", Limit: 9, Near: true})
	if p.Total != 1 || p.Near {
		t.Error(p.Total, subjects(p.Items), subjects(p.Similar))
	}
	p, _ = e.a.List(Filter{Query: "rpeort", Limit: 9, Near: true})
	if p.Total != 1 || p.Near || len(p.Similar) != 4 || !strings.Contains(subjects(p.Similar), "Report|") {
		t.Error(p.Total, subjects(p.Similar))
	}
	p, _ = e.a.List(Filter{Query: "reprot", Limit: 9, Near: true})
	if p.Total == 0 || !p.Near || len(p.Lit) == 0 || len(p.Keys) == 0 {
		t.Error(p.Total, p.Near, p.Lit)
	}
	// An action on all found mails uses only exact matches.
	if p, _ = e.a.List(Filter{Query: "reprot", Limit: 9}); p.Total != 0 {
		t.Error("similar without Near", p.Total)
	}
	if p, _ = e.a.List(Filter{Query: "report", Limit: 9, Sort: "date"}); p.Total != 5 {
		t.Error(p.Total)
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
		at, w, lit := time.Now(), want("ordre numbr"), map[string]bool{}
		for _, x := range all {
			if w.rank(x) < 0 {
				w.near(x, lit)
			}
		}
		best = min(best, time.Since(at))
	}
	if best > time.Second {
		t.Error("too slow:", best)
	}
}
