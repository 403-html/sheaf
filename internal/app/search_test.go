package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/search"
)

func TestSearchInside(t *testing.T) {
	env := setup(t)
	for i, mail := range []demo.Mail{{From: "A <a@x.example>", Subject: "One", Body: "\r\nThe zebra runs"}, {From: "B <b@x.example>", Subject: "Two", Extra: "X-Note: zebra\r\n", Body: "\r\nHi"}, {From: "Zebra <z@x.example>", Subject: "Three", Body: "\r\nzebra"}} {
		mail.At = time.Now().Add(time.Duration(i-10) * time.Hour)
		if err := env.srv.Deliver("work", mail); err != nil {
			t.Fatal(err)
		}
	}
	env.scan()
	found, err := env.a.Inside(t.Context(), search.Filter{Query: "ZEBRA"})
	if err != nil || found.Total != 2 || found.Items[0].Subject != "One" || found.Items[0].Hit != "text" || found.Items[1].Subject != "Two" || found.Items[1].Hit != "head" {
		t.Error(found, err)
	}
	if found, _ = env.a.Inside(t.Context(), search.Filter{Query: "zebra", Account: 2}); found.Total != 0 {
		t.Error("other account", found.Total)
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
	subjects := func(items []*core.Item) (out string) {
		for _, item := range items {
			out += item.Subject + "|"
		}
		return
	}
	found, err := env.a.List(search.Filter{Query: "REPORT", Limit: 9, Near: true})
	if err != nil || found.Total != 5 || found.Near || !strings.HasPrefix(subjects(found.Items), "Report|My report 2|My report 1|") || !strings.HasSuffix(subjects(found.Items), "Reporting line|Preport|") {
		t.Error(found.Total, found.Near, subjects(found.Items), err)
	}
	found, _ = env.a.List(search.Filter{Query: "reporting", Limit: 9, Near: true})
	if found.Total != 1 || found.Near {
		t.Error(found.Total, subjects(found.Items), subjects(found.Similar))
	}
	found, _ = env.a.List(search.Filter{Query: "rpeort", Limit: 9, Near: true})
	if found.Total != 1 || found.Near || len(found.Similar) != 4 || !strings.Contains(subjects(found.Similar), "Report|") {
		t.Error(found.Total, subjects(found.Similar))
	}
	found, _ = env.a.List(search.Filter{Query: "reprot", Limit: 9, Near: true})
	if found.Total == 0 || !found.Near || len(found.Lit) == 0 || len(found.Keys) == 0 {
		t.Error(found.Total, found.Near, found.Lit)
	}
	// An action on all found mails uses only exact matches.
	if found, _ = env.a.List(search.Filter{Query: "reprot", Limit: 9}); found.Total != 0 {
		t.Error("similar without Near", found.Total)
	}
	if found, _ = env.a.List(search.Filter{Query: "report", Limit: 9, Sort: "date"}); found.Total != 5 {
		t.Error(found.Total)
	}
}
