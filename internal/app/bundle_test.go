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
	for _, r := range []store.Rule{{Sender: "a@shop.example", Pattern: "order # sent", Action: "archive"}, {Sender: "a@shop.example", Pattern: "parcel #", Action: toGroup + own}, {Account: 2, Sender: "b@shop.example", Pattern: "**", Action: "spam"}} {
		must(from.st.SetRule(r))
	}
	must(from.st.AddSweep(store.Sweep{Field: "domain", Value: "junk.example", Pattern: "win **"}))
	data, err := from.a.Export()
	must(err)
	if s := string(data); strings.Contains(s, "private") || strings.Contains(s, "10x10") || strings.Contains(s, "127.0.0.1") {
		t.Fatal("the file has too much", s)
	}
	all := Import{File: string(data), Settings: true, Groups: true, Rules: true}
	v, err := to.a.Import(all)
	must(err)
	if v.Settings != 1 || !slices.Equal(v.Groups, []string{"Parcels"}) || v.Changed != 2 || v.Rules != 4 || v.Spam != 2 || v.Skipped != 0 || !slices.Equal(v.Safe, []string{"shop.example"}) {
		t.Fatalf("%+v", v)
	}
	if rs, _ := to.st.Rules(); len(rs) != 0 {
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
	if len(rules) != 3 || !slices.ContainsFunc(rules, func(r store.Rule) bool { return r.Action == toGroup+"own2" }) || !slices.ContainsFunc(rules, func(r store.Rule) bool { return r.Account == 2 }) {
		t.Fatal(rules)
	}
	all.Do = false
	if v, err = to.a.Import(all); err != nil || v.Settings+len(v.Groups)+v.Changed+v.Rules+v.Other+v.Skipped != 0 {
		t.Fatalf("a second time changes nothing: %+v %v", v, err)
	}
}

func TestBundleOfAStranger(t *testing.T) {
	e := setup(t)
	try := func(b Bundle) (*ImportView, error) {
		data, _ := json.Marshal(b)
		return e.a.Import(Import{File: string(data), Settings: true, Groups: true, Rules: true, Do: true})
	}
	for _, text := range []string{"", "-", "{}", "[]", `{"sheaf":2}`, `{"sheaf":"1"}`} {
		if _, err := e.a.Import(Import{File: text, Do: true}); err == nil {
			t.Error("must refuse", text)
		}
	}
	for name, g := range map[string]classify.Builtin{"own1": {Title: "a\x01b"}, "own2": {Title: ""}, "Suspicious": {Off: true}, "Bank": {Icon: `"><x>`}, "own3": {Title: strings.Repeat("a", 31)}} {
		if _, err := try(Bundle{Sheaf: 1, Groups: map[string]classify.Builtin{name: g}}); err == nil {
			t.Error("must refuse", name, g)
		}
	}
	bad := []BundleRule{{"", "a", "keep", ""}, {"a@x.example", "", "keep", ""}, {"a@x.example", "a", "delete", ""}, {"a@x.example", "a", "after:99999", ""}, {"a@x.example", "a", "group:own9", ""},
		{"a@x.example", "a", "group:Suspicious", ""}, {"a@x.example", "a", "archive", "0000"}, {"a@x.example", "# #", "spam", ""}}
	v, err := try(Bundle{Sheaf: 1, Settings: map[string]string{"file": "1", "wrote": "x", "look": "no", "lang": "../x"}, Rules: bad, Deletes: []BundleSweep{{"any", "", "**", ""}, {"x", "a", "a", ""}}})
	if err != nil || v.Skipped != len(bad)+2 || v.Rules != 0 || v.Settings != 0 {
		t.Fatalf("%+v %v", v, err)
	}
	if rs, _ := e.st.Rules(); len(rs) != 0 {
		t.Error(rs)
	}
}
