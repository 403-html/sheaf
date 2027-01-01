package classify

import "testing"

func TestBecause(t *testing.T) {
	policy := Policy{"HR": {Also: []string{"boss@acme.example"}}}
	for _, test := range [][4]string{
		{"a@acme.example", "Udział w rekrutacji", "HR", "rekrutacji"},
		{"no-reply@x.recruitee.com", "Hello", "HR", "x.recruitee.com"},
		{"careers@acme.example", "Hello", "HR", "careers@"},
		{"boss@acme.example", "Hello", "HR", "On your list"},
		{"a@acme.example", "123456 is your code", "Security", "is your code"},
		{"a@acme.example", "Logowanie na nowym urządzeniu", "Security", "nowym urządzeniu"},
		{"a@acme.example", "Pismo – urzędowe poświadczenie", "Government", "urzędowe"},
		{"a@acme.example", "Nowoczesne urządzenia do domu", "", ""},
		{"a@acme.example", "[code] Discussion about owners #34440", "", ""},
		{"a@zbankiem.pl", "Hello", "", ""}, {"a@plusbank.pl", "Hello", "Bank", "plusbank.pl"}, {"a@deutsche-bank.de", "Hello", "Bank", "deutsche-bank.de"},
	} {
		msg := &Msg{FromAddr: test[0], Subject: test[1]}
		if got, why := policy.Locked(msg), policy.BecauseLocked(msg); got != test[2] || why != test[3] {
			t.Errorf("%v: %q %q", test, got, why)
		}
	}
}

func TestRelaysAndSchools(t *testing.T) {
	known := NewKnown(nil, Policy{}, "me@homeexample.pl")
	for _, test := range []struct {
		name, addr, subject string
		bad                 bool
	}{
		{"InPost", "n@smartrecruiters.com", "Your application", false}, {"InPost (via Allegro)", "p@allegromail.pl", "Paczka", false},
		{"Discord", "noreply@discordapp.com", "Terms", false}, {"InPost", "n@parcel-help.example", "Paczka", true},
		{"MetaMask", "info@track.example", "Verify", true}, {"A B", "x@uniexample.edu.jo", "998 zł gotowe", true},
		{"A B", "x@uniexample.edu.jo", "Conference papers", false}, {"A B", "x@uniexample.edu.pl", "Opłata 200 zł", false},
	} {
		if why := known.Suspicious(&Msg{FromName: test.name, FromAddr: test.addr, Subject: test.subject}); len(why) > 0 != test.bad {
			t.Errorf("%v: %v", test, why)
		}
	}
}
