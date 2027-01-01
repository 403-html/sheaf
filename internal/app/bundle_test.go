package app

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/403-html/sheaf/internal/classify"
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
	own, err := from.a.SaveGroup(GroupEdit{Title: "Parcels", Icon: "g-package"})
	must(err)
	other, err := to.a.SaveGroup(GroupEdit{Title: "Taxes"}) // the same internal name, another group
	must(err)
	if own != other {
		t.Fatal("the test needs the same name", own, other)
	}
	must(from.a.SetPref("order", `{"kinds":["`+own+`","Bank"]}`))
	must(from.a.SetPref("frame", "10x10"))
	must(from.st.SetBuiltin("Bank", classify.Builtin{Also: []string{"mybank.example"}, Except: []string{}}))
	must(from.st.SetBuiltin("Suspicious", classify.Builtin{Also: []string{}, Except: []string{"shop.example"}}))
	for _, rule := range []store.Rule{{Sender: "a@shop.example", Pattern: "order # sent", Action: "archive"}, {Sender: "a@shop.example", Pattern: "parcel #", Action: toGroup + own}, {Account: 2, Sender: "b@shop.example", Pattern: "**", Action: "spam"}} {
		must(from.st.SetRule(rule))
	}
	must(from.st.AddSweep(store.Sweep{Field: "domain", Value: "junk.example", Pattern: "win **"}))
	data, err := from.a.Export()
	must(err)
	if text := string(data); strings.Contains(text, "private") || strings.Contains(text, "10x10") || strings.Contains(text, "127.0.0.1") {
		t.Fatal("the file has too much", text)
	}
	all := Import{File: string(data), Settings: true, Groups: true, Rules: true}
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
	if len(rules) != 3 || !slices.ContainsFunc(rules, func(rule store.Rule) bool { return rule.Action == toGroup+"own2" }) || !slices.ContainsFunc(rules, func(rule store.Rule) bool { return rule.Account == 2 }) {
		t.Fatal(rules)
	}
	all.Do = false
	if view, err = to.a.Import(all); err != nil || view.Settings+len(view.Groups)+view.Changed+view.Rules+view.Other+view.Skipped != 0 {
		t.Fatalf("a second time changes nothing: %+v %v", view, err)
	}
}

func TestBundleOfAStranger(t *testing.T) {
	env := setup(t)
	try := func(bundle Bundle) (*ImportView, error) {
		data, _ := json.Marshal(bundle)
		return env.a.Import(Import{File: string(data), Settings: true, Groups: true, Rules: true, Do: true})
	}
	for _, text := range []string{"", "-", "{}", "[]", `{"sheaf":2}`, `{"sheaf":"1"}`} {
		if _, err := env.a.Import(Import{File: text, Do: true}); err == nil {
			t.Error("must refuse", text)
		}
	}
	for name, builtin := range map[string]classify.Builtin{"own1": {Title: "a\x01b"}, "own2": {Title: ""}, "Suspicious": {Off: true}, "Bank": {Icon: `"><x>`}, "own3": {Title: strings.Repeat("a", 31)}} {
		if _, err := try(Bundle{Sheaf: 1, Groups: map[string]classify.Builtin{name: builtin}}); err == nil {
			t.Error("must refuse", name, builtin)
		}
	}
	bad := []BundleRule{{"", "a", "keep", ""}, {"a@x.example", "", "keep", ""}, {"a@x.example", "a", "delete", ""}, {"a@x.example", "a", "after:99999", ""}, {"a@x.example", "a", "group:own9", ""},
		{"a@x.example", "a", "group:Suspicious", ""}, {"a@x.example", "a", "archive", "0000"}, {"a@x.example", "# #", "spam", ""}}
	view, err := try(Bundle{Sheaf: 1, Settings: map[string]string{"file": "1", "wrote": "x", "look": "no", "lang": "../x"}, Rules: bad, Deletes: []BundleSweep{{"any", "", "**", ""}, {"x", "a", "a", ""}}})
	if err != nil || view.Skipped != len(bad)+2 || view.Rules != 0 || view.Settings != 0 {
		t.Fatalf("%+v %v", view, err)
	}
	if rules, _ := env.st.Rules(); len(rules) != 0 {
		t.Error(rules)
	}
}
