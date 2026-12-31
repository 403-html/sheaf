package app

import (
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/store"
)

func TestEditRule(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.send("work", bot, "Report number %d is ready", 4)
	e.send("work", bot, "Backup number %d is done", 3)
	e.scan()
	e.decide(Patterned, 1, "keep")
	rules, _ := e.st.Rules()
	id, old := rules[0].ID, rules[0].Pattern
	total := func() int {
		s, err := e.a.State()
		if err != nil {
			t.Fatal(err)
		}
		return s.Total
	}
	before := total()
	// The preview counts, but it changes nothing.
	v, err := e.a.PreviewEdit(RuleEdit{ID: id, Pattern: old, Action: "archive"})
	if err != nil || v.Pattern != old || v.Count < 3 || total() != before {
		t.Fatal(v, err)
	}
	if v, err := e.a.PreviewEdit(RuleEdit{ID: id, Pattern: old, Action: "after:30"}); err != nil || v.Count != 0 {
		t.Fatal(v, err)
	}
	for _, q := range []RuleEdit{{ID: 99, Pattern: old, Action: "keep"}, {ID: id, Pattern: "", Action: "keep"}, {ID: id, Pattern: "? *", Action: "keep"}, {ID: id, Pattern: old, Action: "burn"},
		{ID: id, Pattern: old, Action: "group:Nope"}, {ID: id, Pattern: old, Action: "after:99999"}, {ID: id, Account: 77, Pattern: old, Action: "keep"}} {
		if _, err := e.a.EditRule(q); err == nil {
			t.Error("accepted", q)
		}
	}
	r, err := e.a.EditRule(RuleEdit{ID: id, Pattern: old, Action: "archive"})
	if err != nil || r.Archived != v.Count || total() != before-v.Count {
		t.Fatal(r, err)
	}
	// All mails are gone from the inbox, and the rule can still change.
	if _, err := e.a.EditRule(RuleEdit{ID: id, Pattern: "Report NUMBER 7 **", Action: "spam"}); err != nil {
		t.Fatal(err)
	}
	rules, _ = e.st.Rules()
	if len(rules) != 1 || rules[0].ID != id || rules[0].Pattern != "report number * **" || rules[0].Action != "spam" {
		t.Fatal(rules)
	}
	if s, _ := e.a.State(); s.Used[ruleKey(id)].Count != v.Count {
		t.Fatal("the history stays with the rule", s.Used)
	}
}

func ruleKey(id int64) string { return "r" + string(rune('0'+id)) }

func TestEditOtherRules(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.scan()
	if err := e.st.AddSweep(store.Sweep{Field: "domain", Value: "a.example", Pattern: "**"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.a.MakeSweep(SweepDraft{ID: 1, Field: "domain", Sender: "x@b.example", Pattern: "Win 500 **", Typed: true}); err != nil {
		t.Fatal(err)
	}
	w, _ := e.st.Sweeps()
	if len(w) != 1 || w[0].ID != 1 || w[0].Value != "b.example" || w[0].Pattern != "win * **" {
		t.Fatal(w)
	}
	if _, err := e.a.MakeSweep(SweepDraft{ID: 5, Field: "domain", Sender: "x@b.example", Pattern: "**"}); err == nil {
		t.Fatal("a removed rule came back")
	}
}

func TestSwapRule(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.send("work", "Eve Fox <eve@firm.example>", "Offer number %d", 4)
	e.scan()
	if err := e.st.AddSweep(store.Sweep{Field: "domain", Value: "other.example", Pattern: "**"}); err != nil {
		t.Fatal(err)
	}
	rule := RuleEdit{Sender: "Eve@firm.example", Pattern: "**", Action: "spam"}
	v, err := e.a.PreviewEdit(rule)
	if err != nil || v.Count != 4 {
		t.Fatal(v, err)
	}
	// A mistake keeps the old rule.
	for _, q := range []Swap{{Old: "s1"}, {Old: "s1", Rule: &RuleEdit{Sender: "eve", Pattern: "**", Action: "spam"}}, {Old: "s1", Sweep: &SweepDraft{Field: "sender", Sender: "x", Pattern: "**"}},
		{Old: "s9", Rule: &rule}} {
		if _, err := e.a.SwapRule(q); err == nil {
			t.Error("accepted", q)
		}
	}
	if f, _ := e.st.Sweeps(); len(f) != 1 {
		t.Fatal(f)
	}
	r, err := e.a.SwapRule(Swap{Old: "s1", Rule: &rule})
	if err != nil || r.Spam != v.Count || len(r.Errors) > 0 {
		t.Fatal(r, err)
	}
	f, _ := e.st.Sweeps()
	rs, _ := e.st.Rules()
	if len(f) != 0 || len(rs) != 1 || rs[0].Sender != "eve@firm.example" || rs[0].Action != "spam" {
		t.Fatal(f, rs)
	}
	if _, err := e.a.SwapRule(Swap{Old: ruleKey(rs[0].ID), Sweep: &SweepDraft{Field: "sender", Sender: "eve@firm.example", Pattern: "Offer 5", Typed: true}}); err != nil {
		t.Fatal(err)
	}
	rs, _ = e.st.Rules()
	w, _ := e.st.Sweeps()
	if len(rs) != 0 || len(w) != 1 || w[0].Pattern != "offer *" {
		t.Fatal(rs, w)
	}
}

func TestSwapToGroup(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	e.send("work", "Team <team@jobs.example>", "Hello number %d", 2)
	e.scan()
	if err := e.st.AddSweep(store.Sweep{Field: "domain", Value: "jobs.example", Pattern: "**"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.a.SwapRule(Swap{Old: "s1", Group: "Nope", Word: "jobs.example"}); err == nil {
		t.Fatal("unknown group")
	}
	if _, err := e.a.SwapRule(Swap{Old: "s1", Group: "HR", Word: "jobs.example"}); err != nil {
		t.Fatal(err)
	}
	if f, _ := e.st.Sweeps(); len(f) != 0 {
		t.Fatal(f)
	}
	if _, r := e.row(Protected); r.Counts[1] != 2 || r.Reasons[0] != "HR" {
		t.Fatal(r)
	}
}
