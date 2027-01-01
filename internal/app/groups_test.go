package app

import (
	"testing"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/rules"
	"github.com/403-html/sheaf/internal/store"
)

func TestOwnGroups(t *testing.T) {
	env := setup(t)
	env.send("work", bot, "Report number %d is ready", 4)
	env.scan()
	name, err := env.a.SaveGroup(rules.GroupEdit{Title: "  Family  trip ", Icon: "g-plane"})
	if err != nil || name != "own1" {
		t.Fatal(name, err)
	}
	for _, edit := range []rules.GroupEdit{{}, {Title: "family trip"}, {Title: "x", Icon: "<b>"}, {Name: "own7", Title: "x"}, {Name: "People", Title: "x"}, {Title: "0123456789012345678901234567890"}} {
		if _, err := env.a.SaveGroup(edit); err == nil {
			t.Fatal("saved", edit)
		}
	}
	// A sender goes to the group, and the words of the group stay after a new name.
	if err := env.a.SetGroup("bot@x.example", name); err != nil {
		t.Fatal(err)
	}
	if _, row := env.row(groups.Protected); row.Counts[1] != 4 || row.Reasons[0] != name || row.Because[0] != "On your list" {
		t.Fatal(*row)
	}
	if _, err := env.a.SaveGroup(rules.GroupEdit{Name: name, Title: "Trips"}); err != nil {
		t.Fatal(err)
	}
	if err := env.a.SetBuiltin(name, classify.Builtin{Also: []string{"x.example"}}); err != nil {
		t.Fatal(err)
	}
	policy, _ := env.st.Policy()
	if builtin := policy[name]; builtin.Title != "Trips" || len(builtin.Also) != 1 {
		t.Fatal(builtin)
	}
	// A built-in group can have another name, and the reset of all keeps own groups.
	if _, err := env.a.SaveGroup(rules.GroupEdit{Name: "HR", Title: "Job"}); err != nil {
		t.Fatal(err)
	}
	if err := env.a.ResetBuiltin(""); err != nil {
		t.Fatal(err)
	}
	if policy, _ = env.st.Policy(); len(policy) != 1 || policy[name].Title != "Trips" {
		t.Fatal(policy)
	}
	if env.a.ResetBuiltin(name) == nil || env.a.RemoveGroup("Bank") == nil || env.a.SetBuiltin("own9", classify.Builtin{}) == nil {
		t.Fatal("no error")
	}
	// One pattern can lead to the group. It goes away with the group.
	if err := env.a.SetBuiltin(name, classify.Builtin{}); err != nil {
		t.Fatal(err)
	}
	if err := env.a.SetPatternGroup("bot@x.example", "report number * is ready", name); err != nil {
		t.Fatal(err)
	}
	if err := env.st.SetRule(store.Rule{Sender: "a@x.example", Pattern: "**", Action: "keep"}); err != nil {
		t.Fatal(err)
	}
	if _, row := env.row(groups.Protected); row.Counts[1] != 4 {
		t.Fatal(*row)
	}
	if err := env.a.RemoveGroup(name); err != nil {
		t.Fatal(err)
	}
	rules, _ := env.st.Rules()
	policy, _ = env.st.Policy()
	if _, row := env.row(groups.Patterned); row.Counts[1] != 4 || len(rules) != 1 || len(policy) != 0 {
		t.Fatal(*row, rules, policy)
	}
}

func TestOwnGroupOrder(t *testing.T) {
	policy := classify.Policy{"own2": {Title: "B", Also: []string{"bank.example"}}, "own10": {Title: "C", Also: []string{"bank.example"}}}
	for subj, want := range map[string]string{"Your login code 123456": "Security", "Your bank statement": "own2"} {
		if got := policy.Locked(&classify.Msg{FromAddr: "info@bank.example", Subject: subj}); got != want {
			t.Error(subj, got)
		}
	}
	if narrow := policy.Names(); narrow[7] != "own2" || narrow[8] != "own10" || narrow[9] != "Suspicious" {
		t.Error(narrow)
	}
}
