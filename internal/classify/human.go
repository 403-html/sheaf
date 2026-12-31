package classify

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Names of roles and systems. They fit an address, but they are not a person.
var roleWord = regexp.MustCompile(`^(admin|administrator|system|team|support|service|customer|contact|kontakt|careers?|jobs?|hr|recruit\w*|rekrutacja|hiring|program|center|centre|account|accounts|konto|mail|email|info|office|biuro|newsletter|contractors|guardian|noreply|usercenter|store|shop|sklep|faktur\w*|efaktur\w*|payment|billing|daemon|test|user|client|klient\w*|security|serwis|obsluga|web|www|bot|app)$`)

// plain writes a name in small Latin letters: "Gęśleń" becomes "geslen".
func plain(s string) string {
	s = strings.NewReplacer("ł", "l", "Ł", "l", "ß", "ss", "ø", "o", "Ø", "o", "đ", "d", "æ", "ae").Replace(s)
	return strings.ToLower(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, norm.NFKD.String(s)))
}

// nameWords returns the words of a display name that can be a part of an address.
// "known" is false if the name says nothing: it is empty, an address, or not in Latin letters.
func nameWords(m *Msg) (out []string, known bool) {
	if strings.Contains(m.FromName, "@") {
		return nil, false
	}
	for _, w := range strings.FieldsFunc(plain(m.FromName), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if !unicode.Is(unicode.Latin, []rune(w)[0]) {
			return nil, false
		}
		if len(w) >= 3 {
			out = append(out, w)
		}
	}
	return out, len(out) > 0
}

// fits reports whether a word of the name is in the address, as in
// "Anna Nowak" <a.nowak@...>.
func fits(m *Msg) bool {
	local, _, _ := strings.Cut(plain(m.Sender()), "@")
	words, _ := nameWords(m)
	first := ""
	for _, w := range strings.Fields(plain(m.FromName)) {
		first += w[:1]
	}
	if len(first) >= 2 && local == first { // "Anna Nowak" <an@...>
		return true
	}
	for _, w := range words {
		if !roleWord.MatchString(w) && strings.Contains(local, w) {
			return true
		}
	}
	return false
}

// Misfit reports a name that has nothing to do with the address. Senders of fakes
// change both all the time. A shared mailbox can have any name.
func Misfit(m *Msg) bool {
	words, known := nameWords(m)
	if !known || fits(m) || Service(m.Sender()) || relays(m.Sender()) {
		return false
	}
	local, host, _ := strings.Cut(plain(m.Sender()), "@")
	if robotLocal.MatchString(local) || roleWord.MatchString(local) {
		return false
	}
	for _, w := range words { // a company that writes from its own domain
		if strings.Contains(host, w) && !roleWord.MatchString(w) {
			return false
		}
	}
	return true
}

// Human reports whether the mail shows signs of a person: an answer, a discussion
// list, or a name that fits the address.
func Human(m *Msg) bool {
	if m.ListPost {
		return true
	}
	if Answered(m) {
		return !Misfit(m) || Shared(Domain(m.Sender())) // friends can have any nickname
	}
	return fits(m) && !Service(m.Sender()) && !relays(m.Sender())
}
