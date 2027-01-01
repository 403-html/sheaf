package classify

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/403-html/sheaf/internal/pattern"

	"github.com/403-html/sheaf/internal/memo"
)

const (
	oddSwaps = 4 // changes between letters and digits in a random address
)

// Shared mailboxes of shops and services. A person can also answer from one.
var serviceLocal = regexp.MustCompile(`(^|[._+-])(info|service|support|kontakt|contact|hello|hallo|sklep|esklep|e-sklep|shop|store|portal|biuro|office|admin|bok|obsluga|kundenservice|team|help|helpdesk|sales|zamowienia|poczta|community|survey|feedback|promo|promocje|zakupy|offers)([._+-]|\d*$)`)

// Service reports whether the address belongs to a company, not to one person.
func Service(addr string) bool {
	local, _, _ := strings.Cut(strings.ToLower(addr), "@")
	own := label(Domain(addr))
	return serviceLocal.MatchString(local) || len(own) >= 2 && strings.Contains(local, own)
}

var (
	bracketCode = regexp.MustCompile(`[\[({~]\s*([A-Za-z0-9-]{4,})\s*[\])}~]?`)
	emptyReply  = regexp.MustCompile(`(?i)^\s*(re|fwd?|odp|aw)[\s.:!?]*$`)
	splitWord   = regexp.MustCompile(`(\p{L}~){3,}|(\p{L}_){3,}|\p{L}_{2,}[\p{L}\d]`)
	prize       = regexp.MustCompile(`(\bbtc\b|bitcoin|kasyn|casino|\bwon\b|you win|wygra|zwycięz|gratulacj|nagrod|congratulations|gewonnen|gewinn|kredyt|pożyczk|\bloan\b|donation|darowizn|inheritance|spadek po|beneficiary|zarabia|zarobi|dochód|euro dziennie|million|milion|saldo|erekcj|\bseks|\bsex|potencj|masturb|odchudz|schudn|waga wskaże|dating|randk|bon(u|em)? podarunk|gift ?card|(aktualizację|update) (informacji o )?(płatnoś|payment)|ostatnie przypomnienie|potwierdzenia wy|brak potwierdz)`)
	freeMail    = words("gmail googlemail hotmail outlook live yahoo wp o2 onet interia op vp gmx web icloud aol proton protonmail free mail")
)

// Shared reports a mail provider, where the domain says nothing about the sender.
func Shared(domain string) bool { return freeMail[label(domain)] }

// swaps counts changes between letters and digits. Real names have few.
func swaps(text string) int {
	count, last := 0, 0
	for _, char := range text {
		kind := 1
		if unicode.IsDigit(char) {
			kind = 2
		} else if !unicode.IsLetter(char) {
			kind = 0
		}
		if kind != 0 && last != 0 && kind != last {
			count++
		}
		last = kind
	}
	return count
}

// trick finds letters that only look normal, so that filters miss the word.
func trick(text string) bool { return tricks(text) }

var tricks = memo.Of(hasTrick)

func hasTrick(text string) bool {
	if splitWord.MatchString(text) {
		return true
	}
	for _, word := range strings.FieldsFunc(text, func(char rune) bool { return !unicode.IsLetter(char) && !unicode.IsDigit(char) }) {
		odd := 0
		for _, char := range word {
			if char >= 0x1D400 && char <= 0x1D7FF || char >= 0x1D00 && char <= 0x1D7F || char == 'ɴ' || char == 'ɪ' || char == 'ʀ' {
				odd++
			}
		}
		if odd > 1 || mixedScript(word) {
			return true
		}
	}
	return false
}

// bait is what a fake delivery, message or refund promises. Shops use the same words,
// so it counts only with a name that does not fit the address.
var bait = regexp.MustCompile(`(pakiet|paczk|przesył|dostaw|doręcz|dostarcz|wysyłk|poczt[aęy] głosow|(now|gotow)\S* (wiadomoś|poczt|powiadomi)|wiadomość (jest|czeka|od)|czeka na (ciebie|twoj)|zaproszeni|niespodziank|potwierd|wypłat|zwrot|skontaktowa|próbował|media ?markt|samsung|kaufland|payback|przegapi|odbierz|jest gotow|wybrani|zarejestr|your (parcel|package)|delivery)`)

// coins is a sum of cryptocurrency, as in "0.7495 BTC".
var coins = regexp.MustCompile(`\d[.,]\d+\W*btc\b`)

var moneySum = regexp.MustCompile(`\d ?(zł|pln|eur|euro|usd|€|\$)|[$€] ?\d`)

// farSchool reports a school in a country where the user has no account.
func (k *Known) farSchool(dom string) bool {
	tld := dom[strings.LastIndex(dom, ".")+1:]
	return len(k.home) > 0 && len(tld) == 2 && !k.home[tld] && academic.MatchString(dom)
}

var academic = regexp.MustCompile(`(^|\.)(edu|ac)\.[a-z]{2}$`)

// The signs of a scam that other signs build on.
const (
	signOwnName = "your user name"
	signMoney   = "money or prize words"
	signTrick   = "trick letters"
)

// signs collects what looks like a scam. A clear sign counts also for a domain that writes often.
type signs struct {
	why   []string
	clear bool
}

func (s *signs) add(found bool, sign string) {
	if found {
		s.why = append(s.why, sign)
	}
}

func (s *signs) addClear(found bool, sign string) {
	s.add(found, sign)
	s.clear = s.clear || found
}

// scam lists weak signs. One sign alone proves nothing.
func (k *Known) scam(msg *Msg) []string {
	dom, addr := Domain(msg.Sender()), strings.ToLower(msg.Sender())
	hasProof := msg.AuthPass || msg.ListUnsub
	hasTrick := trick(msg.FromName) || trick(msg.Subject)
	if k.addrs[msg.Kind][addr] >= knownMin {
		// A fake can write often too. Trick letters without any proof of the sender show it.
		if !hasProof && hasTrick {
			return []string{signTrick}
		}
		return nil
	}
	text := fold(strings.NewReplacer("_", " ", "/", "").Replace(msg.FromName + " " + msg.Subject))
	found := &signs{}
	found.add(slices.ContainsFunc(k.me, func(own string) bool { return strings.Contains(text, own) }), signOwnName)
	found.addClear(hasCode(msg.Subject), "a random code")
	found.addClear(isRandom(addr), "a random address")
	found.addClear(hasTrick, signTrick)
	found.add(k.promisesMoney(dom, text), signMoney)
	found.add(coins.MatchString(text), "a sum of bitcoin")
	if !hasProof {
		found.unproved(msg, bait.MatchString(text) && !freeMail[label(dom)])
	}
	// Hacked school accounts send a lot of scam.
	found.addClear(len(found.why) > 0 && k.farSchool(dom), "a foreign school")
	if emptyReply.MatchString(msg.Subject) && isOneLoudWord(msg.FromName) {
		found.why = append(found.why, "an empty reply", "a name in capitals")
	}
	// Spam also comes many times from one domain, so then a clear sign is needed.
	isCommon := k.domains[msg.Kind][dom] >= knownMin && !freeMail[label(dom)]
	if len(found.why) < 2 || isCommon && !found.clear {
		return nil
	}
	return found.why
}

func (k *Known) promisesMoney(dom, text string) bool {
	return prize.MatchString(text) || k.farSchool(dom) && moneySum.MatchString(text)
}

func isOneLoudWord(name string) bool {
	return name != "" && !strings.Contains(name, " ") && strings.ToUpper(name) == name
}

// unproved adds the signs of a mail without any proof of its sender.
func (s *signs) unproved(msg *Msg, lure bool) {
	if Misfit(msg) && (len(s.why) > 0 || lure) {
		s.add(true, "a name that does not fit the address")
		s.add(lure, "a fake delivery or message")
	}
	// A login name and a promise of money together are never from a shop.
	s.clear = s.clear || slices.Contains(s.why, signOwnName) && slices.Contains(s.why, signMoney)
}

// codeLength is the shortest code that is only letters in an odd mix of cases.
const codeLength = 5

func hasCode(subject string) bool {
	return slices.ContainsFunc(bracketCode.FindAllStringSubmatch(subject, -1), func(match []string) bool {
		inner := match[1]
		mixed := strings.ToLower(inner) != inner && strings.ToUpper(inner) != inner && inner[1:] != strings.ToLower(inner[1:])
		return swaps(inner) >= 2 || mixed && len(inner) >= codeLength
	})
}

func isRandom(addr string) bool {
	parts := strings.FieldsFunc(addr, func(char rune) bool { return strings.ContainsRune("@+.-_", char) })
	return slices.ContainsFunc(parts, func(part string) bool { return swaps(part) >= oddSwaps })
}

// brandIn finds a brand in a display name, also as "Allegro80" or "0rlen".
func brandIn(name string) string { return brandsIn(name) }

var brandsIn = memo.Of(findBrand)

func findBrand(name string) string {
	for i, word := range strings.FieldsFunc(fold(name), func(char rune) bool { return !unicode.IsLetter(char) && !unicode.IsDigit(char) }) {
		bare := strings.TrimRightFunc(word, unicode.IsDigit)
		if i > 0 && bare == word && !mixedScript(word) {
			continue // a later word counts only if it is written in a strange way
		}
		for brand := range brands {
			if bare == brand || homoglyph.Replace(bare) == homoglyph.Replace(brand) {
				return brand
			}
		}
	}
	return ""
}

// Answered reports whether a subject is a reply, so a person can be behind it.
func Answered(msg *Msg) bool { return pattern.IsReply(msg.Subject) }
