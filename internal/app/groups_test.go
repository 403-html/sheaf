package app

import (
	"testing"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/store"
)

func TestOwnGroups(t *testing.T) {
	e := setup(t)
	e.send("work", bot, "Report number %d is ready", 4)
	e.scan()
	name, err := e.a.SaveGroup(GroupEdit{Title: "  Family  trip ", Icon: "g-plane"})
	if err != nil || name != "own1" {
		t.Fatal(name, err)
	}
	for _, q := range []GroupEdit{{}, {Title: "family trip"}, {Title: "x", Icon: "<b>"}, {Name: "own7", Title: "x"}, {Name: "People", Title: "x"}, {Title: "0123456789012345678901234567890"}} {
		if _, err := e.a.SaveGroup(q); err == nil {
			t.Fatal("saved", q)
		}
	}
	// A sender goes to the group, and the words of the group stay after a new name.
	if err := e.a.SetGroup("bot@x.example", name); err != nil {
		t.Fatal(err)
	}
	if _, r := e.row(Protected); r.Counts[1] != 4 || r.Reasons[0] != name || r.Because[0] != "On your list" {
		t.Fatal(*r)
	}
	if _, err := e.a.SaveGroup(GroupEdit{Name: name, Title: "Trips"}); err != nil {
		t.Fatal(err)
	}
	if err := e.a.SetBuiltin(name, classify.Builtin{Also: []string{"x.example"}}); err != nil {
		t.Fatal(err)
	}
	p, _ := e.st.Policy()
	if b := p[name]; b.Title != "Trips" || len(b.Also) != 1 {
		t.Fatal(b)
	}
	// A built-in group can have another name, and the reset of all keeps own groups.
	if _, err := e.a.SaveGroup(GroupEdit{Name: "HR", Title: "Job"}); err != nil {
		t.Fatal(err)
	}
	if err := e.a.ResetBuiltin(""); err != nil {
		t.Fatal(err)
	}
	if p, _ = e.st.Policy(); len(p) != 1 || p[name].Title != "Trips" {
		t.Fatal(p)
	}
	if e.a.ResetBuiltin(name) == nil || e.a.RemoveGroup("Bank") == nil || e.a.SetBuiltin("own9", classify.Builtin{}) == nil {
		t.Fatal("no error")
	}
	// One pattern can lead to the group. It goes away with the group.
	if err := e.a.SetBuiltin(name, classify.Builtin{}); err != nil {
		t.Fatal(err)
	}
	if err := e.a.SetPatternGroup("bot@x.example", "report number * is ready", name); err != nil {
		t.Fatal(err)
	}
	if err := e.st.SetRule(store.Rule{Sender: "a@x.example", Pattern: "**", Action: "keep"}); err != nil {
		t.Fatal(err)
	}
	if _, r := e.row(Protected); r.Counts[1] != 4 {
		t.Fatal(*r)
	}
	if err := e.a.RemoveGroup(name); err != nil {
		t.Fatal(err)
	}
	rules, _ := e.st.Rules()
	p, _ = e.st.Policy()
	if _, r := e.row(Patterned); r.Counts[1] != 4 || len(rules) != 1 || len(p) != 0 {
		t.Fatal(*r, rules, p)
	}
}

func TestOwnGroupOrder(t *testing.T) {
	p := classify.Policy{"own2": {Title: "B", Also: []string{"bank.example"}}, "own10": {Title: "C", Also: []string{"bank.example"}}}
	for subj, want := range map[string]string{"Your login code 123456": "Security", "Your bank statement": "own2"} {
		if got := p.Locked(&classify.Msg{FromAddr: "info@bank.example", Subject: subj}); got != want {
			t.Error(subj, got)
		}
	}
	if n := p.Names(); n[7] != "own2" || n[8] != "own10" || n[9] != "Suspicious" {
		t.Error(n)
	}
}
