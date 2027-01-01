package rules

import (
	"strings"
	"testing"

	"github.com/403-html/sheaf/internal/store"
)

func TestGoodPref(t *testing.T) {
	for _, test := range []struct {
		name, value string
		want        bool
	}{
		{"lang", "pl", true}, {"lang", "../x", false}, {"details", "1", true}, {"kinds", "0", true}, {"kinds", "yes", false},
		{"look", `{"a":1}`, true}, {"look", "null", false}, {"look", `{"a":"` + strings.Repeat("x", maxText) + `"}`, false}, {"look", "{\"a\":\"\xff\"}", false},
	} {
		if got := goodPref(test.name, test.value); got != test.want {
			t.Errorf("%s %.20q: %v", test.name, test.value, got)
		}
	}
}

func TestSavedID(t *testing.T) {
	list := []store.Rule{{ID: 4, Sender: "a", Pattern: "x"}, {ID: 5, Account: 1, Sender: "a", Pattern: "x"}}
	if savedID(list, store.Rule{Account: 1, Sender: "a", Pattern: "x"}) != 5 || savedID(list, store.Rule{Sender: "b", Pattern: "x"}) != 0 {
		t.Error("the account, the sender and the pattern must all fit")
	}
}
