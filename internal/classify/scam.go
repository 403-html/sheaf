package classify

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/403-html/sheaf/internal/pattern"

	"github.com/403-html/sheaf/internal/memo"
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
func swaps(s string) int {
	n, last := 0, 0
	for _, r := range s {
		k := 1
		if unicode.IsDigit(r) {
			k = 2
		} else if !unicode.IsLetter(r) {
			k = 0
		}
		if k != 0 && last != 0 && k != last {
			n++
		}
		last = k
	}
	return n
}

// trick finds letters that only look normal, so that filters miss the word.
func trick(s string) bool { return tricks(s) }

var tricks = memo.Of(hasTrick)

func hasTrick(s string) bool {
	if splitWord.MatchString(s) {
		return true
	}
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		odd := 0
		for _, r := range w {
			if r >= 0x1D400 && r <= 0x1D7FF || r >= 0x1D00 && r <= 0x1D7F || r == 'ɴ' || r == 'ɪ' || r == 'ʀ' {
				odd++
			}
		}
		if odd > 1 || mixedScript(w) {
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

// scam lists weak signs. One sign alone proves nothing.
func (k *Known) scam(m *Msg) []string {
	dom, addr := Domain(m.Sender()), strings.ToLower(m.Sender())
	if k.addrs[m.Kind][addr] >= knownMin {
		// A fake can write often too. Trick letters without any proof of the sender show it.
		if !m.AuthPass && !m.ListUnsub && (trick(m.FromName) || trick(m.Subject)) {
			return []string{"trick letters"}
		}
		return nil
	}
	// Spam also comes many times from one domain, so then a clear sign is needed.
	common, clear := k.domains[m.Kind][dom] >= knownMin && !freeMail[label(dom)], false
	var why []string
	text := fold(strings.NewReplacer("_", " ", "/", "").Replace(m.FromName + " " + m.Subject))
	for _, me := range k.me {
		if strings.Contains(text, me) {
			why = append(why, "your user name")
			break
		}
	}
	code := false
	for _, c := range bracketCode.FindAllStringSubmatch(m.Subject, -1) {
		s := c[1]
		mixed := strings.ToLower(s) != s && strings.ToUpper(s) != s && s[1:] != strings.ToLower(s[1:])
		code = code || swaps(s) >= 2 || mixed && len(s) >= 5
	}
	if code {
		why, clear = append(why, "a random code"), true
	}
	for _, p := range strings.FieldsFunc(addr, func(r rune) bool { return strings.ContainsRune("@+.-_", r) }) {
		if swaps(p) >= 4 {
			why, clear = append(why, "a random address"), true
			break
		}
	}
	if trick(m.FromName) || trick(m.Subject) {
		why, clear = append(why, "trick letters"), true
	}
	if prize.MatchString(text) {
		why = append(why, "money or prize words")
	} else if k.farSchool(dom) && moneySum.MatchString(text) {
		why = append(why, "money or prize words")
	}
	if coins.MatchString(text) {
		why = append(why, "a sum of bitcoin")
	}
	if named := len(why); !m.ListUnsub && !m.AuthPass {
		lure := bait.MatchString(text) && !freeMail[label(dom)]
		if Misfit(m) && (named > 0 || lure) {
			why = append(why, "a name that does not fit the address")
			if lure {
				why = append(why, "a fake delivery or message")
			}
		}
		// A login name and a promise of money together are never from a shop.
		clear = clear || slices.Contains(why, "your user name") && slices.Contains(why, "money or prize words")
	}
	// Hacked school accounts send a lot of scam.
	if len(why) > 0 && k.farSchool(dom) {
		why, clear = append(why, "a foreign school"), true
	}
	if emptyReply.MatchString(m.Subject) && m.FromName != "" && !strings.Contains(m.FromName, " ") && strings.ToUpper(m.FromName) == m.FromName {
		why = append(why, "an empty reply", "a name in capitals")
	}
	if len(why) < 2 || common && !clear {
		return nil
	}
	return why
}

// brandIn finds a brand in a display name, also as "Allegro80" or "0rlen".
func brandIn(name string) string { return brandsIn(name) }

var brandsIn = memo.Of(findBrand)

func findBrand(name string) string {
	for i, w := range strings.FieldsFunc(fold(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		bare := strings.TrimRightFunc(w, unicode.IsDigit)
		if i > 0 && bare == w && !mixedScript(w) {
			continue // a later word counts only if it is written in a strange way
		}
		for b := range brands {
			if bare == b || homoglyph.Replace(bare) == homoglyph.Replace(b) {
				return b
			}
		}
	}
	return ""
}

// Answered reports whether a subject is a reply, so a person can be behind it.
func Answered(m *Msg) bool { return pattern.IsReply(m.Subject) }
