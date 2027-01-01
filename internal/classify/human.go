package classify

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const (
	shortestName = 3 // bytes
)

// Names of roles and systems. They fit an address, but they are not a person.
var roleWord = regexp.MustCompile(`^(admin|administrator|system|team|support|service|customer|contact|kontakt|careers?|jobs?|hr|recruit\w*|rekrutacja|hiring|program|center|centre|account|accounts|konto|mail|email|info|office|biuro|newsletter|contractors|guardian|noreply|usercenter|store|shop|sklep|faktur\w*|efaktur\w*|payment|billing|daemon|test|user|client|klient\w*|security|serwis|obsluga|web|www|bot|app)$`)

// plain writes a name in small Latin letters: "Gęśleń" becomes "geslen".
func plain(text string) string {
	text = strings.NewReplacer("ł", "l", "Ł", "l", "ß", "ss", "ø", "o", "Ø", "o", "đ", "d", "æ", "ae").Replace(text)
	return strings.ToLower(strings.Map(func(char rune) rune {
		if unicode.Is(unicode.Mn, char) {
			return -1
		}
		return char
	}, norm.NFKD.String(text)))
}

// nameWords returns the words of a display name that can be a part of an address.
// "known" is false if the name says nothing: it is empty, an address, or not in Latin letters.
func nameWords(msg *Msg) (out []string, known bool) {
	if strings.Contains(msg.FromName, "@") {
		return nil, false
	}
	for _, word := range strings.FieldsFunc(plain(msg.FromName), func(char rune) bool { return !unicode.IsLetter(char) }) {
		if !unicode.Is(unicode.Latin, []rune(word)[0]) {
			return nil, false
		}
		if len(word) >= shortestName {
			out = append(out, word)
		}
	}
	return out, len(out) > 0
}

// fits reports whether a word of the name is in the address, as in
// "Anna Nowak" <a.nowak@...>.
func fits(msg *Msg) bool {
	local, _, _ := strings.Cut(plain(msg.Sender()), "@")
	words, _ := nameWords(msg)
	first := ""
	for _, word := range strings.Fields(plain(msg.FromName)) {
		first += word[:1]
	}
	if len(first) >= 2 && local == first { // "Anna Nowak" <an@...>
		return true
	}
	for _, word := range words {
		if !roleWord.MatchString(word) && strings.Contains(local, word) {
			return true
		}
	}
	return false
}

// Misfit reports a name that has nothing to do with the address. Senders of fakes
// change both all the time. A shared mailbox can have any name.
func Misfit(msg *Msg) bool {
	words, known := nameWords(msg)
	if !known || fits(msg) || Service(msg.Sender()) || relays(msg.Sender()) {
		return false
	}
	local, host, _ := strings.Cut(plain(msg.Sender()), "@")
	if robotLocal.MatchString(local) || roleWord.MatchString(local) {
		return false
	}
	for _, word := range words { // a company that writes from its own domain
		if strings.Contains(host, word) && !roleWord.MatchString(word) {
			return false
		}
	}
	return true
}

// Human reports whether the mail shows signs of a person: an answer, a discussion
// list, or a name that fits the address.
func Human(msg *Msg) bool {
	if msg.ListPost {
		return true
	}
	if Answered(msg) {
		return !Misfit(msg) || Shared(Domain(msg.Sender())) // friends can have any nickname
	}
	return fits(msg) && !Service(msg.Sender()) && !relays(msg.Sender())
}
