package app

import (
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/rules"
	"github.com/403-html/sheaf/internal/store"
)

func TestEditRule(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", bot, "Report number %d is ready", 4)
	env.send("work", bot, "Backup number %d is done", 3)
	env.scan()
	env.decide(groups.Patterned, 1, "keep")
	ruleList, _ := env.st.Rules()
	id, old := ruleList[0].ID, ruleList[0].Pattern
	total := func() int {
		state, err := env.a.State()
		if err != nil {
			t.Fatal(err)
		}
		return state.Total
	}
	before := total()
	// The preview counts, but it changes nothing.
	view, err := env.a.PreviewEdit(rules.RuleEdit{ID: id, Pattern: old, Action: "archive"})
	if err != nil || view.Pattern != old || view.Count < 3 || total() != before {
		t.Fatal(view, err)
	}
	if oneView, err := env.a.PreviewEdit(rules.RuleEdit{ID: id, Pattern: old, Action: "after:30"}); err != nil || oneView.Count != 0 {
		t.Fatal(oneView, err)
	}
	for _, edit := range []rules.RuleEdit{{ID: 99, Pattern: old, Action: "keep"}, {ID: id, Pattern: "", Action: "keep"}, {ID: id, Pattern: "? *", Action: "keep"}, {ID: id, Pattern: old, Action: "burn"},
		{ID: id, Pattern: old, Action: "group:Nope"}, {ID: id, Pattern: old, Action: "after:99999"}, {ID: id, Account: 77, Pattern: old, Action: "keep"}} {
		if _, err := env.a.EditRule(edit); err == nil {
			t.Error("accepted", edit)
		}
	}
	result, err := env.a.EditRule(rules.RuleEdit{ID: id, Pattern: old, Action: "archive"})
	if err != nil || result.Archived != view.Count || total() != before-view.Count {
		t.Fatal(result, err)
	}
	// All mails are gone from the inbox, and the rule can still change.
	if _, err := env.a.EditRule(rules.RuleEdit{ID: id, Pattern: "Report NUMBER 7 **", Action: "spam"}); err != nil {
		t.Fatal(err)
	}
	ruleList, _ = env.st.Rules()
	if len(ruleList) != 1 || ruleList[0].ID != id || ruleList[0].Pattern != "report number * **" || ruleList[0].Action != "spam" {
		t.Fatal(ruleList)
	}
	if state, _ := env.a.State(); state.Used[ruleKey(id)].Count != view.Count {
		t.Fatal("the history stays with the rule", state.Used)
	}
}

func ruleKey(id int64) string { return "r" + string(rune('0'+id)) }

func TestEditOtherRules(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.scan()
	if err := env.st.AddSweep(store.Sweep{Field: "domain", Value: "a.example", Pattern: "**"}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.a.MakeSweep(rules.SweepDraft{ID: 1, Field: "domain", Sender: "x@b.example", Pattern: "Win 500 **", Typed: true}); err != nil {
		t.Fatal(err)
	}
	sweeps, _ := env.st.Sweeps()
	if len(sweeps) != 1 || sweeps[0].ID != 1 || sweeps[0].Value != "b.example" || sweeps[0].Pattern != "win * **" {
		t.Fatal(sweeps)
	}
	if _, err := env.a.MakeSweep(rules.SweepDraft{ID: 5, Field: "domain", Sender: "x@b.example", Pattern: "**"}); err == nil {
		t.Fatal("a removed rule came back")
	}
}

func TestSwapRule(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", "Eve Fox <eve@firm.example>", "Offer number %d", 4)
	env.scan()
	if err := env.st.AddSweep(store.Sweep{Field: "domain", Value: "other.example", Pattern: "**"}); err != nil {
		t.Fatal(err)
	}
	rule := rules.RuleEdit{Sender: "Eve@firm.example", Pattern: "**", Action: "spam"}
	view, err := env.a.PreviewEdit(rule)
	if err != nil || view.Count != 4 {
		t.Fatal(view, err)
	}
	// A mistake keeps the old rule.
	for _, swap := range []rules.Swap{{Old: "s1"}, {Old: "s1", Rule: &rules.RuleEdit{Sender: "eve", Pattern: "**", Action: "spam"}}, {Old: "s1", Sweep: &rules.SweepDraft{Field: "sender", Sender: "x", Pattern: "**"}},
		{Old: "s9", Rule: &rule}} {
		if _, err := env.a.SwapRule(swap); err == nil {
			t.Error("accepted", swap)
		}
	}
	if sweeps, _ := env.st.Sweeps(); len(sweeps) != 1 {
		t.Fatal(sweeps)
	}
	result, err := env.a.SwapRule(rules.Swap{Old: "s1", Rule: &rule})
	if err != nil || result.Spam != view.Count || len(result.Errors) > 0 {
		t.Fatal(result, err)
	}
	oneSweeps, _ := env.st.Sweeps()
	ruleList, _ := env.st.Rules()
	if len(oneSweeps) != 0 || len(ruleList) != 1 || ruleList[0].Sender != "eve@firm.example" || ruleList[0].Action != "spam" {
		t.Fatal(oneSweeps, ruleList)
	}
	if _, err := env.a.SwapRule(rules.Swap{Old: ruleKey(ruleList[0].ID), Sweep: &rules.SweepDraft{Field: "sender", Sender: "eve@firm.example", Pattern: "Offer 5", Typed: true}}); err != nil {
		t.Fatal(err)
	}
	ruleList, _ = env.st.Rules()
	otherSweeps, _ := env.st.Sweeps()
	if len(ruleList) != 0 || len(otherSweeps) != 1 || otherSweeps[0].Pattern != "offer *" {
		t.Fatal(ruleList, otherSweeps)
	}
}

func TestSwapToGroup(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", "Team <team@jobs.example>", "Hello number %d", 2)
	env.scan()
	if err := env.st.AddSweep(store.Sweep{Field: "domain", Value: "jobs.example", Pattern: "**"}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.a.SwapRule(rules.Swap{Old: "s1", Group: "Nope", Word: "jobs.example"}); err == nil {
		t.Fatal("unknown group")
	}
	if _, err := env.a.SwapRule(rules.Swap{Old: "s1", Group: "HR", Word: "jobs.example"}); err != nil {
		t.Fatal(err)
	}
	if sweeps, _ := env.st.Sweeps(); len(sweeps) != 0 {
		t.Fatal(sweeps)
	}
	if _, row := env.row(groups.Protected); row.Counts[1] != 2 || row.Reasons[0] != "HR" {
		t.Fatal(row)
	}
}
