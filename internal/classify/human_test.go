package classify

import "testing"

func TestHuman(t *testing.T) {
	for _, test := range []struct {
		name, addr, subj string
		want             bool
	}{
		{"Łukasz Gęśleń", "l.geslen@firma.example", "Hello", true},
		{"Guran, Dominika", "dominika.guran@x.example", "Meeting", true},
		{"Anna Nowak", "an@x.example", "Hello", true},
		{"Kasia", "kicia22@wp.example", "Re: Saturday", true}, // a nickname, but an answer
		{"", "jt@shop.example", "Re: your question", true},
		{"Shop", "kontakt@shop.example", "Re: Order 12", true},
		{"Disney+", "disneyplus@mail.disneyplus.com", "New login", false},
		{"Workday", "system@successfactors.com", "Thank you", false},
		{"Anna Kowalska", "anna@acme.recruitee.com", "Thank you for your application", false},
		{"Otto Birkwood", "bingo@highting.example", "An open invitation", false},
		{"Otto Birkwood", "bingo@highting.example", "RE: Your parcel", false},
		{"", "mdac@imi.example", "Registration", false},
		{"Нина", "nina@x.example", "Hello", false},
	} {
		if got := Human(&Msg{FromName: test.name, FromAddr: test.addr, Subject: test.subj}); got != test.want {
			t.Errorf("%s <%s> %q: %v", test.name, test.addr, test.subj, got)
		}
	}
}

func TestMisfitScam(t *testing.T) {
	known := NewKnown(nil, nil, "someuser@wp.example")
	for _, test := range []struct {
		name, addr, subj string
		want             bool
	}{
		{"Mira Fernhill", "darzo@fortra.example", "Nie udało nam się dostarczyć paczki", true},
		{"PGE eBOK", "aalhas@schuldorf.example", "Masz zwrot 998,00 zł", true},
		{"Marcin", "esaad2040@colonel.example", "someuser", true},
		{"Violetta Marshgate", "lisa1@gmail.com", "Transfer_to_your_Bitcoin_address_0.7495_BTC", true},
		{"IKEA", "do-not-reply@ikea.com", "Potwierdzenie płatności", false},
		{"Kurier DPD", "kurierdpd3@dpd.com.pl", "Bezpieczne doręczenie Twojej paczki", false},
		{"Zespół GLS Poland", "satysfakcja@gls-poland.com.pl", "Zaproszenie do badania", false},
		{"SHOPNAME (Allegro)", "abc1def2gh@allegromail.pl", "Twoja paczka", false},
		{"Kasia", "kicia22@wp.example", "Zaproszenie na urodziny", false},
		{"Anna Nowak", "a.nowak@x.example", "Paczka dla Ciebie", false},
	} {
		if why := known.Suspicious(&Msg{FromName: test.name, FromAddr: test.addr, Subject: test.subj}); len(why) > 0 != test.want {
			t.Errorf("%s: %v", test.name, why)
		}
	}
	shop := NewKnown(nil, nil, "someuser@wp.example")
	if why := shop.Suspicious(&Msg{FromName: "Shop", FromAddr: "news@shop.example", Subject: "Wygraj nagrody", ListUnsub: true}); len(why) > 0 {
		t.Error(why)
	}
}
