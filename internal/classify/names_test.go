package classify

import (
	"regexp"
	"slices"
	"testing"
)

const bank = "Bank"

func TestLookalike(t *testing.T) {
	for _, test := range []struct {
		first, second string
		want          bool
	}{
		{"paypal", "paypal", false}, {"paypa1", "paypal", true}, {"paypol", "paypal", true}, {"payapl", "paypal", true},
		{"papal", "paypal", true}, {"pppal", "paypal", false}, {"paper", "paypal", false}, {"ing", "img", false},
	} {
		if got := lookalike(test.first, test.second); got != test.want {
			t.Errorf("%v: %v", test, got)
		}
	}
	if editDistance1("paypal", "paypal") {
		t.Error("the same name has no difference")
	}
}

func TestSameBrand(t *testing.T) {
	for _, own := range brands {
		names := []string{}
		for name := range own {
			names = append(names, name)
		}
		if !sameBrand(names[0], names[len(names)-1]) {
			t.Error(names)
		}
	}
	if sameBrand("paypal", "nobody") {
		t.Error("nobody has no brand")
	}
}

// The group of the user for one mail wins, but not after the group is gone or off.
func TestGroupOfOneMail(t *testing.T) {
	for want, policy := range map[string]Policy{
		"own1": {"own1": {Title: "Trips"}}, "Bank": {bank: {Auto: true}, "own1": {Off: true}}, "": {},
	} {
		if got := policy.Protected(&Msg{FromAddr: "a@plusbank.pl", Subject: "Hello", Group: "own1"}); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	policy := Policy{"own1": {Title: "Trips"}}
	if policy.Title("own1") != "Trips" || policy.Title(bank) != bank {
		t.Error(policy.Title("own1"), policy.Title(bank))
	}
}

func TestMailToListIsHuman(t *testing.T) {
	msg := &Msg{FromName: "Shop", FromAddr: "no-reply@shop.example", Subject: "Hello"}
	if Human(msg) {
		t.Error("a machine is no person")
	}
	if msg.ListPost = true; !Human(msg) {
		t.Error("people write to a discussion list")
	}
}

func TestListOfExpression(t *testing.T) {
	for text, want := range map[string][]string{"a.*b": {"a … b"}, "ab*": {"a"}, "x(y|z)": {"xy", "xz"}} {
		if got := list(regexp.MustCompile(text)); !slices.Equal(got, want) {
			t.Errorf("%s: %q", text, got)
		}
	}
}

func TestFoundNothing(t *testing.T) {
	if got := (&rule{subject: regexp.MustCompile("invoice")}).found(&Msg{FromAddr: "a@b.example", Subject: "Hello"}); got != "" {
		t.Error(got)
	}
}
