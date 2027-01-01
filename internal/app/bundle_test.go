package app

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/rules"
	"github.com/403-html/sheaf/internal/store"
)

func TestBundle(t *testing.T) {
	from, to := setup(t), setup(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	own, err := from.a.SaveGroup(rules.GroupEdit{Title: "Parcels", Icon: "g-package"})
	must(err)
	other, err := to.a.SaveGroup(rules.GroupEdit{Title: "Taxes"}) // the same internal name, another group
	must(err)
	if own != other {
		t.Fatal("the test needs the same name", own, other)
	}
	must(from.a.SetPref("order", `{"kinds":["`+own+`","Bank"]}`))
	must(from.a.SetPref("frame", "10x10"))
	must(from.st.SetBuiltin("Bank", classify.Builtin{Also: []string{"mybank.example"}, Except: []string{}}))
	must(from.st.SetBuiltin("Suspicious", classify.Builtin{Also: []string{}, Except: []string{"shop.example"}}))
	for _, rule := range []store.Rule{{Sender: "a@shop.example", Pattern: "order # sent", Action: "archive"}, {Sender: "a@shop.example", Pattern: "parcel #", Action: groups.ToGroup + own}, {Account: 2, Sender: "b@shop.example", Pattern: "**", Action: "spam"}} {
		must(from.st.SetRule(rule))
	}
	must(from.st.AddSweep(store.Sweep{Field: "domain", Value: "junk.example", Pattern: "win **"}))
	data, err := from.a.Export()
	must(err)
	if text := string(data); strings.Contains(text, "private") || strings.Contains(text, "10x10") || strings.Contains(text, "127.0.0.1") {
		t.Fatal("the file has too much", text)
	}
	all := rules.Import{File: string(data), Settings: true, Groups: true, Rules: true}
	view, err := to.a.Import(all)
	must(err)
	if view.Settings != 1 || !slices.Equal(view.Groups, []string{"Parcels"}) || view.Changed != 2 || view.Rules != 4 || view.Spam != 2 || view.Skipped != 0 || !slices.Equal(view.Safe, []string{"shop.example"}) {
		t.Fatalf("%+v", view)
	}
	if oneRules, _ := to.st.Rules(); len(oneRules) != 0 {
		t.Fatal("a look must not change anything")
	}
	all.Do = true
	_, err = to.a.Import(all)
	must(err)
	policy, _ := to.st.Policy()
	prefs, _ := to.st.Prefs()
	rules, _ := to.st.Rules()
	if policy["own1"].Title != "Taxes" || policy["own2"].Title != "Parcels" || prefs["order"] != `{"kinds":["own2","Bank"]}` {
		t.Fatal(policy, prefs)
	}
	if len(rules) != 3 || !slices.ContainsFunc(rules, func(rule store.Rule) bool { return rule.Action == groups.ToGroup+"own2" }) || !slices.ContainsFunc(rules, func(rule store.Rule) bool { return rule.Account == 2 }) {
		t.Fatal(rules)
	}
	all.Do = false
	if view, err = to.a.Import(all); err != nil || view.Settings+len(view.Groups)+view.Changed+view.Rules+view.Other+view.Skipped != 0 {
		t.Fatalf("a second time changes nothing: %+v %v", view, err)
	}
}

func TestBundleOfAStranger(t *testing.T) {
	env := setup(t)
	try := func(bundle rules.Bundle) (*rules.ImportView, error) {
		data, _ := json.Marshal(bundle)
		return env.a.Import(rules.Import{File: string(data), Settings: true, Groups: true, Rules: true, Do: true})
	}
	for _, text := range []string{"", "-", "{}", "[]", `{"sheaf":2}`, `{"sheaf":"1"}`} {
		if _, err := env.a.Import(rules.Import{File: text, Do: true}); err == nil {
			t.Error("must refuse", text)
		}
	}
	for name, builtin := range map[string]classify.Builtin{"own1": {Title: "a\x01b"}, "own2": {Title: ""}, "Suspicious": {Off: true}, "Bank": {Icon: `"><x>`}, "own3": {Title: strings.Repeat("a", 31)}} {
		if _, err := try(rules.Bundle{Sheaf: 1, Groups: map[string]classify.Builtin{name: builtin}}); err == nil {
			t.Error("must refuse", name, builtin)
		}
	}
	bad := []rules.BundleRule{{Sender: "", Pattern: "a", Action: "keep", Only: ""}, {Sender: "a@x.example", Pattern: "", Action: "keep", Only: ""}, {Sender: "a@x.example", Pattern: "a", Action: "delete", Only: ""}, {Sender: "a@x.example", Pattern: "a", Action: "after:99999", Only: ""}, {Sender: "a@x.example", Pattern: "a", Action: "group:own9", Only: ""},
		{Sender: "a@x.example", Pattern: "a", Action: "group:Suspicious", Only: ""}, {Sender: "a@x.example", Pattern: "a", Action: "archive", Only: "0000"}, {Sender: "a@x.example", Pattern: "# #", Action: "spam", Only: ""}}
	view, err := try(rules.Bundle{Sheaf: 1, Settings: map[string]string{"file": "1", "wrote": "x", "look": "no", "lang": "../x"}, Rules: bad, Deletes: []rules.BundleSweep{{Field: "any", Value: "", Pattern: "**", Only: ""}, {Field: "x", Value: "a", Pattern: "a", Only: ""}}})
	if err != nil || view.Skipped != len(bad)+2 || view.Rules != 0 || view.Settings != 0 {
		t.Fatalf("%+v %v", view, err)
	}
	if rules, _ := env.st.Rules(); len(rules) != 0 {
		t.Error(rules)
	}
}
