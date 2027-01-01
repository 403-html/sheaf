package classify

import "testing"

func TestAutomated(t *testing.T) {
	for _, test := range []struct {
		m    Msg
		want bool
	}{
		{Msg{FromAddr: "no-reply@x.com"}, true},
		{Msg{FromAddr: "notifications@github.com"}, true},
		{Msg{FromAddr: "anna@x.com"}, false},
		{Msg{FromAddr: "newsom@x.com"}, false},
		{Msg{FromAddr: "anna@x.com", ListUnsub: true}, true},
		{Msg{FromAddr: "anna@x.com", ListUnsub: true, ListPost: true}, false},
		{Msg{FromAddr: "anna@x.com", Auto: "auto-replied"}, false},
	} {
		if Automated(&test.m) != test.want {
			t.Errorf("%+v", test.m)
		}
	}
}

func TestProtected(t *testing.T) {
	for _, test := range []struct{ addr, subj, want string }{
		{"noreply@github.com", "Your login code is 123456", "Security"},
		{"noreply@x.com", "Setze dein Passwort zurück", "Security"},
		{"noreply@x.com", "Zresetuj hasło", "Security"},
		{"noreply@personio.de", "Hello", "HR"}, {"hr@acme.com", "Hello", "HR"}, {"a@acme.com", "Your payslip", "HR"}, {"a@acme.com", "Rekrutacja: QA", "HR"}, {"a@acme.com", "Your application at Revbox", "HR"}, {"a@acme.com", "Update your application", ""},
		{"info@mbank.pl", "Hello", "Bank"}, {"info@ing.de", "Hello", "Bank"},
		{"info@doctolib.de", "Hello", "Health"},
		{"a@irs.gov", "Hello", "Government"}, {"a@podatki.gov.pl", "Hello", "Government"}, {"a@tax.service.gov.uk", "Hello", "Government"},
		{"a@mit.edu", "Hello", "School"}, {"a@ox.ac.uk", "Hello", "School"},
		{"notifications@github.com", "[a/b] Run failed: CI", ""}, {"news@shopping.com", "Weekly deals", ""},
	} {
		if got := Policy(nil).Locked(&Msg{FromAddr: test.addr, Subject: test.subj}); got != test.want {
			t.Errorf("%s %q: got %q, want %q", test.addr, test.subj, got, test.want)
		}
	}
}

func TestSuspicious(t *testing.T) {
	var msgs []*Msg
	for range 10 {
		msgs = append(msgs, &Msg{Kind: "work", FromName: "Acme Robot", FromAddr: "bot@acmecorp.com"})
	}
	known := NewKnown(msgs, nil)
	for _, test := range []struct {
		m    Msg
		want bool
	}{
		{Msg{FromName: "PayPal", FromAddr: "a@paypa1.com"}, true},
		{Msg{FromName: "x", FromAddr: "a@xn--pypal-4ve.com"}, true}, // Cyrillic "a"
		{Msg{FromName: "x", FromAddr: "a@paypal-login.com"}, true},
		{Msg{FromName: "GitHub", FromAddr: "a@evil.com"}, true},
		{Msg{FromName: "anna@bank.com", FromAddr: "a@evil.com"}, true},
		{Msg{FromAddr: "a@x.com", DMARCFail: true}, true},
		{Msg{Kind: "work", FromAddr: "a@acmec0rp.com"}, true},
		{Msg{Kind: "work", FromName: "Acme Robot", FromAddr: "a@other.com"}, true},
		{Msg{Kind: "private", FromAddr: "a@acmec0rp.com"}, false}, // work does not leak into private
		{Msg{Kind: "work", FromAddr: "bot@acmecorp.com"}, false},
		{Msg{FromName: "GitHub", FromAddr: "a@github.com"}, false},
		{Msg{FromName: "Amazon", FromAddr: "a@amazon.co.uk"}, false},
		{Msg{FromName: "Google", FromAddr: "a@youtube.com"}, false},
		{Msg{FromName: "Müller", FromAddr: "a@xn--mller-kva.de"}, false},
	} {
		if got := known.Suspicious(&test.m); len(got) > 0 != test.want {
			t.Errorf("%+v: %v", test.m, got)
		}
	}
}

func TestPolicy(t *testing.T) {
	policy := Policy{
		"Bank":       {Also: []string{"my-broker.example", "depot"}, Except: []string{"news@mbank.pl"}},
		"HR":         {Off: true},
		"People":     {Also: []string{"bot@friend.example"}, Except: []string{"shop.example"}},
		"Suspicious": {Also: []string{"bad.example"}, Except: []string{"github-news.com"}},
	}
	for _, test := range []struct{ addr, subj, want string }{
		{"x@mail.my-broker.example", "Hello", "Bank"}, {"x@y.example", "Your Depot statement", "Bank"}, {"x@y.example", "Jobdepot", ""},
		{"news@mbank.pl", "Hello", ""}, {"info@mbank.pl", "Hello", "Bank"}, {"x@notmy-broker.example", "Hello", ""}, {"hr@y.example", "Your payslip", ""},
	} {
		if got := policy.Locked(&Msg{FromAddr: test.addr, Subject: test.subj}); got != test.want {
			t.Errorf("%s %q: got %q", test.addr, test.subj, got)
		}
	}
	for first, want := range map[string]bool{"bot@friend.example": true, "anna@shop.example": false, "anna@y.example": true, "noreply@y.example": false} {
		if policy.Person(&Msg{FromAddr: first}, false) != want {
			t.Error(first)
		}
	}
	known := NewKnown(nil, policy)
	for _, test := range []struct {
		m    Msg
		want bool
	}{
		{Msg{FromAddr: "a@github-news.com"}, false}, {Msg{FromAddr: "a@github-news.com", DMARCFail: true}, true}, {Msg{FromAddr: "a@bad.example"}, true}, {Msg{FromAddr: "a@github-x.com"}, true},
	} {
		if len(known.Suspicious(&test.m)) > 0 != test.want {
			t.Errorf("%+v", test.m)
		}
	}
	builtin := Builtin{Also: []string{" @Example.COM ", "example.com", ""}}
	if err := builtin.Check("People"); err != nil || len(builtin.Also) != 1 || builtin.Also[0] != "example.com" {
		t.Error(builtin, err)
	}
	for name, bad := range map[string]Builtin{"People": {Also: []string{"some word"}}, "Suspicious": {Off: true}, "Starred": {Also: []string{"a.example"}}, "Bank": {Also: []string{"ab"}}, "Nope": {}} {
		if bad.Check(name) == nil {
			t.Error(name)
		}
	}
}

func TestScam(t *testing.T) {
	known := NewKnown(nil, nil, "someuser@wp.example")
	for _, test := range []struct {
		name, addr, subj string
		want             bool
	}{
		{"WALTER", "abc@mail.uniexample.edu.pl", "RE.", true},
		{"Supermarket Gift41", "info@deal.example", "Card for someuser [BALdWGgg5]", true},
		{"Nеtflіх", "sms@play.example", "Action needed", true}, // Cyrillic letters
		{"BitQT", "a@b.example", "RE: someuser, earn bitcoin", true},
		{"InPost via Empik", "orders@empik.com", "Your parcel", false},
		{"Anna Nowak", "anna@y.example", "Re:", false},
		{"Forum", "noreply@forum.example", "Welcome someuser", false},
		{"Shop", "info@shop.example", "Order [A1234] is ready", false},
	} {
		if why := known.Suspicious(&Msg{FromName: test.name, FromAddr: test.addr, Subject: test.subj}); len(why) > 0 != test.want {
			t.Errorf("%s: %v", test.name, why)
		}
	}
	for first, want := range map[string]bool{"sklep@7x.example": true, "uber.us@uber.com": true, "joe@joesite.example": false, "monik@gmail.com": false, "info2@x.example": true} {
		if Service(first) != want {
			t.Error(first)
		}
	}
}

func TestTrick(t *testing.T) {
	for text, want := range map[string]bool{
		"W~y~g~r~a": true, "B_o_n_us": true, "𝐖𝐢𝐧 now": true, "ɴɪce": true, "Nеtflіх": true,
		"Plain words": false, "snake_case_name": false, "one ɴ": false, "Привет": false, "": false,
	} {
		if hasTrick(text) != want {
			t.Errorf("%q: want %v", text, want)
		}
	}
	for text, want := range map[string]int{"a1b2": 3, "a-1": 0, "abc": 0, "12-34": 0} {
		if got := swaps(text); got != want {
			t.Errorf("%q: %d", text, got)
		}
	}
}

// A fake can write often. Only a proof of the sender makes its odd letters fine.
func TestTrickOfKnownSender(t *testing.T) {
	var old []*Msg
	for range knownMin {
		old = append(old, &Msg{FromAddr: "win@fake.example", Subject: "Hi"})
	}
	known := NewKnown(old, nil)
	for _, test := range []struct {
		subject string
		hasAuth bool
		want    int
	}{{"𝐖𝐢𝐧 now", false, 1}, {"𝐖𝐢𝐧 now", true, 0}, {"Hi", false, 0}} {
		if why := known.scam(&Msg{FromAddr: "win@fake.example", Subject: test.subject, AuthPass: test.hasAuth}); len(why) != test.want {
			t.Errorf("%v: %v", test, why)
		}
	}
}
