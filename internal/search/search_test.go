package search

import (
	"fmt"
	"testing"
	"time"

	"github.com/403-html/sheaf/internal/core"
)

func TestSearchRank(t *testing.T) {
	wanted := want("  PayPal ")
	for want, words := range []core.Text{
		core.TextOf("PayPal", "", "", "x", ""), core.TextOf("", "service@paypal.pl", "", "PayPal", ""), core.TextOf("Paypalace", "", "", "x", ""),
		core.TextOf("A", "", "", "PAYPAL", ""), core.TextOf("A", "", "", "Your PayPal bill", ""), core.TextOf("A", "", "", "Your PayPalace", ""),
		core.TextOf("MyPaypal", "", "", "x", ""), core.TextOf("A", "", "", "MyPaypal", ""), {}, {}, core.TextOf("A", "", "", "x", "Paypal"),
	} {
		if got := wanted.rank(words); words.All != "" && got != want {
			t.Error(want, got, words.All)
		}
	}
	two := want("order shop")
	if first, second, number := two.rank(core.TextOf("Shop", "", "", "Order 5", "")), two.rank(core.TextOf("Bookshop", "", "", "Reorder", "")), two.rank(core.TextOf("Shop", "", "", "Hi", "")); first != 8 || second != 9 || number != -1 {
		t.Error(first, second, number)
	}
	if want("ksiazki").rank(core.TextOf("", "", "", "KSIĄŻKI", "")) != 3 {
		t.Error("case and accents do not count")
	}
}

func TestSearchNear(t *testing.T) {
	mail := core.TextOf("PayPal", "no-reply@github.com", "", "Faktura za GitHub Actions", "")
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

func TestSearchFast(t *testing.T) {
	var all []core.Text
	for i := range 20000 {
		all = append(all, core.TextOf(fmt.Sprint("Sender ", i%900), fmt.Sprintf("news%d@shop%d.example", i%900, i%700), "", fmt.Sprint("Your order number ", i, " is on its way today"), ""))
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
