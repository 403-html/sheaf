// Package classify decides which group a mail belongs to, before patterns.
package classify

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
	"golang.org/x/text/unicode/norm"

	"github.com/403-html/sheaf/internal/memo"
	"github.com/403-html/sheaf/internal/pattern"
)

// Msg holds the header facts of one mail. Bodies are never read.
type Msg struct {
	ID          int64
	Account     int64
	Kind        string // work or private
	Folder      string // set for spam only
	UIDValidity uint32
	UID         uint32
	MessageID   string
	FromName    string
	FromAddr    string
	ManyFrom    bool // more than one or an unreadable From address
	Subject     string
	Date        int64
	Flagged     bool
	Seen        bool
	AuthPass    bool   // the mail server verified the sender (DMARC)
	Unsub       string // List-Unsubscribe, or a link from the text
	UnsubPost   bool   // one-click unsubscribe (RFC 8058)
	To          string // not stored
	Auto        string // Auto-Submitted, or Precedence
	ListUnsub   bool
	ListPost    bool
	DMARCFail   bool
	SpamFlag    bool   // the mail provider calls it spam
	Group       string // the group of the user for this one mail
	Kept        bool   // the app moved it from a folder of the user to the inbox
}

func words(text string) map[string]bool {
	set := map[string]bool{}
	for _, word := range strings.Fields(text) {
		set[word] = true
	}
	return set
}

// Domain returns the registrable domain of an address, in Unicode.
func Domain(addr string) string { return domains(addr) }

var domains = memo.Of(domain)

func domain(addr string) string {
	host := addr[strings.LastIndex(addr, "@")+1:]
	if readable, err := idna.ToUnicode(host); err == nil {
		host = readable
	}
	if domain, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		return domain
	}
	return host
}

func label(domain string) string { return strings.SplitN(domain, ".", 2)[0] }

// ---- automated ----

var robotLocal = regexp.MustCompile(`(^|[._+-])(no-?reply|do-?not-?reply|donotreply|notifications?|notify|news|newsletters?|mailer|mailer-daemon|postmaster|alerts?|automated?|bot|jenkins|builds?|ci|updates?|digest|marketing|billing|invoices?|receipts?|orders?|shipping|nicht-?antworten|powiadomieni[ae])([._+-]|\d*$)`)

// Automated reports whether a machine sent the mail.
func Automated(msg *Msg) bool {
	auto := strings.ToLower(msg.Auto)
	if strings.HasPrefix(auto, "auto-replied") {
		return false // an out-of-office reply comes from a person
	}
	local, _, _ := strings.Cut(strings.ToLower(msg.Sender()), "@")
	if robotLocal.MatchString(local) {
		return true
	}
	if msg.ListPost {
		return false // a discussion list carries mail from people
	}
	return msg.ListUnsub || strings.HasPrefix(auto, "auto-") || strings.HasPrefix(auto, "bulk")
}

// ---- protected ----

type rule struct {
	reason          string
	domain, subject *regexp.Regexp
	local           *regexp.Regexp
}

var protected = []rule{
	{NameSecurity, nil, regexp.MustCompile(`(password|passwor|passcode|kennwort|hasł|(verification|login|log-in|security|access|recovery|confirmation|sign-in|one-time) ?codes?|\botp\b|\b2fa\b|\bmfa\b|two-factor|zwei-faktor|one-time|new (sign-?in|login|device)|sign-?in attempt|log-?in attempt|unusual (activity|sign)|verify your|confirm your (e-?mail|account|identity)|ssh key|access token|magic link|(anmelde|bestätigungs|sicherheits|zugangs)-?code|neue anmeldung|neues gerät|kod (weryfik|logow|dostęp|bezpiecz|potwierdz|zabezpiecz)|nowe logowanie|now(e|ego|ym) urządzeni|(wykryto|nowe) logowani|(zalogowano|zalogowania) się|\b\d{4,8}\b[^\d]{0,20}\b(code|kod)\b|\b(code|kod)\b[^\d]{0,20}\b\d{4,8}\b)`), nil},
	{"HR", regexp.MustCompile(`^(personio|workday|myworkday|bamboohr|hibob|gusto|deel|adp|datev|greenhouse|lever|smartrecruiters|teamtailor|recruitee|workable|workablemail|talentlyft|recruitify|recruitis|hrlink|manatal|enboarder|rexx-recruitment|kenjo|factorialhr|ashbyhq|jobvite|icims|breezy|traffit|erecruiter|elevato|successfactors)\b|^(hiring|careers?|recruiting|recruitment)\.`),
		regexp.MustCompile(`(\bpay ?slips?\b|payroll|\bsalary\b|employment contract|performance review|parental leave|sick leave|human resources|gehalt|lohnabrechnung|entgeltabrechnung|arbeitsvertrag|krankmeldung|elternzeit|wynagrodzeni|umowa o prac|umowę o prac|\bkadry\b|zwolnieni[ea] lekarski|(your|job) application (to|for|at|with)|received your application|application (received|submitted)|thank you for (applying|your application)|applying (to|for|at)\b|(otrzymania|przesłanie) aplikacji|zgłoszeni\S* na stanowisko|(job|phone|technical) interview|interview (invitation|with)|\bjob offer\b|\btimesheets?\b|b2b contract|\bbewerbung|vorstellungsgespräch|arbeitszeugnis|umow[aęy] (zleceni|o dzieło|b2b)|rozmow\S* (kwalifikacyjn|rekrutacyjn)|\brekrutacj|kandydatur|aplikacj\S* na stanowisko|świadectw\S* pracy|wnios\S* (o urlop|urlopow))`),
		regexp.MustCompile(`(^|[._+-])(hr|payroll|people|people-?ops|personal|personalabteilung|recruiting|recruitment|careers?|benefits|kadry|place|rekrutacja|lohn)([._+-]|$)`)},
	{"Bank", regexp.MustCompile(`((^|[.-])bank|bank[.-]|^(sparkasse|paypal|revolut|wise|n26|ing|santander|pkobp|pekao|ipko|barclays|hsbc|chase|citi|wellsfargo|amex|americanexpress|klarna|bnpparibas|raiffeisen|bunq|monzo|dkb|visa|mastercard|blik)\.)`), nil, nil},
	{"Health", regexp.MustCompile(`(clinic|klinik|klinika|hospital|szpital|krankenkasse|health(\.|-|care)|medic|^(doctolib|znanylekarz|docplanner|tk|aok|barmer|dak|luxmed|enel-med|nfz|nhs|jameda)\.)`),
		regexp.MustCompile(`(lab results|prescription|medical|arzttermin|befund|rezept\b|wizyta lekarska|wyniki badań|recept[ay]\b|skierowanie)`), nil},
	{"Government", regexp.MustCompile(`((^|\.)(gov|gouv|gob|mil|govt|bund|europa)(\.|$)|^(elster|epuap|zus|bundesagentur|arbeitsagentur|service-bw)\.)`),
		regexp.MustCompile(`(steuerbescheid|finanzamt|tax return|\burząd\b|\burzęd(u|em|zie|y|ow))`), nil},
	{"School", regexp.MustCompile(`((^|\.)(edu|ac|sch|k12)(\.|$)|school|schule|szkol|^uni-|^tu-|universi|uniwersy|^librus\.|kindergarten|przedszkol)`), nil, nil},
}

// looksLike has one bit for each kind in protected. The key is the sender, a new line and the subject.
var looksLike = memo.Of(func(key string) (bits int) {
	sender, subject, _ := strings.Cut(key, "\n")
	subj, dom := pattern.Clean(subject), Domain(sender)
	local, host, _ := strings.Cut(strings.ToLower(sender), "@")
	for i, rule := range protected {
		if rule.subject != nil && rule.subject.MatchString(subj) ||
			rule.domain != nil && (rule.domain.MatchString(dom) || rule.domain.MatchString(host)) ||
			rule.local != nil && rule.local.MatchString(local) {
			bits |= 1 << i
		}
	}
	return
})

// ---- suspicious ----

var brands = map[string]map[string]bool{
	"paypal": words("paypal"), "apple": words("apple icloud"), "netflix": words("netflix"), "gitlab": words("gitlab"),
	"google":    words("google googlemail gmail youtube withgoogle googlecloud"),
	"microsoft": words("microsoft microsoftonline office office365 azure live outlook sharepointonline"),
	"amazon":    words("amazon amazonaws primevideo audible"), "github": words("github"),
	"facebook": words("facebook facebookmail meta metamail"), "instagram": words("instagram"), "linkedin": words("linkedin"),
	"dropbox": words("dropbox dropboxmail"), "docusign": words("docusign"), "dhl": words("dhl dhl-news"), "ebay": words("ebay"),
	"spotify": words("spotify"), "discord": words("discord discordapp"), "metamask": words("metamask"), "allegro": words("allegro"), "inpost": words("inpost inpostpay paczkomaty"), "stripe": words("stripe"),
	"adobe": words("adobe adobesign"), "revolut": words("revolut"), "atlassian": words("atlassian"), "slack": words("slack slack-mail"),
	"biedronka": words("biedronka"), "lidl": words("lidl"), "dpd": words("dpd"), "ikea": words("ikea"), "rossmann": words("rossmann"), "orlen": words("orlen"), "decathlon": words("decathlon"),
	"pge": words("pge gkpge"), "ipko": words("ipko pkobp"), "mbank": words("mbank"), "ryanair": words("ryanair ryanairmail ryanairemail"), "nespresso": words("nespresso"), "sephora": words("sephora"), "uniswap": words("uniswap"), "coinmarketcap": words("coinmarketcap"),
	"kaufland": words("kaufland"), "zabka": words("zabka zappka"), "żabka": words("zabka zappka"),
}

const knownMin = 5 // mails needed before a sender helps expose a fake

// Known holds senders seen often, separately for work and private mail.
type Known struct {
	domains map[string]map[string]int            // kind, domain
	names   map[string]map[string]map[string]int // kind, display name, domain
	rule    Builtin
	addrs   map[string]map[string]int // kind, address
	me      []string                  // user names of the accounts
	home    map[string]bool           // countries of the accounts, such as pl
}

// NewKnown learns the usual senders. The last arguments are the own addresses.
func NewKnown(msgs []*Msg, policy Policy, own ...string) *Known {
	known := &Known{map[string]map[string]int{}, map[string]map[string]map[string]int{}, policy[NameSuspicious], map[string]map[string]int{}, nil, map[string]bool{}}
	for _, address := range own {
		if tld := address[strings.LastIndex(address, ".")+1:]; len(tld) == 2 {
			known.home[strings.ToLower(tld)] = true
		}
		if local, _, _ := strings.Cut(strings.ToLower(address), "@"); len(local) >= 5 && !Service(address) {
			known.me = append(known.me, local)
		}
	}
	for _, msg := range msgs {
		if known.domains[msg.Kind] == nil {
			known.domains[msg.Kind] = map[string]int{}
			known.names[msg.Kind] = map[string]map[string]int{}
			known.addrs[msg.Kind] = map[string]int{}
		}
		domain := Domain(msg.Sender())
		known.domains[msg.Kind][domain]++
		known.addrs[msg.Kind][msg.Sender()]++
		if name := fold(msg.FromName); name != "" && Automated(msg) {
			if known.names[msg.Kind][name] == nil {
				known.names[msg.Kind][name] = map[string]int{}
			}
			known.names[msg.Kind][name][domain]++
		}
	}
	return known
}

// relays reports a service that writes for other companies under their names.
func relays(addr string) bool {
	_, host, _ := strings.Cut(strings.ToLower(addr), "@")
	return hiders[host] || host == "allegromail.pl" || protected[1].domain.MatchString(Domain(addr))
}

func sameBrand(first, second string) bool {
	for _, own := range brands {
		if own[first] && own[second] {
			return true
		}
	}
	return false
}

func fold(text string) string {
	return strings.Join(strings.Fields(strings.ToLower(norm.NFKC.String(text))), " ")
}

var (
	homoglyph = strings.NewReplacer(
		"а", "a", "е", "e", "о", "o", "р", "p", "с", "c", "у", "y", "х", "x", "і", "i", "ѕ", "s", "ј", "j", "ԁ", "d", "ӏ", "l", "һ", "h", "к", "k", "м", "m", "т", "t", "в", "b", "н", "h",
		"α", "a", "ο", "o", "ρ", "p", "ν", "v", "ι", "i", "κ", "k", "τ", "t", "ε", "e",
		"0", "o", "1", "l", "3", "e", "5", "s", "rn", "m", "vv", "w", "-", "")
	addrInName = regexp.MustCompile(`[^\s<>"'(]+@([\p{L}\d-]+\.)+\p{L}{2,}`)
)

func editDistance1(first, second string) bool {
	shorter, longer := []rune(first), []rune(second)
	if len(shorter) > len(longer) {
		shorter, longer = longer, shorter
	}
	if len(longer)-len(shorter) > 1 {
		return false
	}
	i := 0
	for i < len(shorter) && shorter[i] == longer[i] {
		i++
	}
	if len(shorter) == len(longer) {
		if i == len(shorter) {
			return false
		}
		swap := i+1 < len(shorter) && shorter[i] == longer[i+1] && shorter[i+1] == longer[i] && string(shorter[i+2:]) == string(longer[i+2:])
		return swap || string(shorter[i+1:]) == string(longer[i+1:])
	}
	return string(shorter[i:]) == string(longer[i+1:])
}

func lookalike(first, second string) bool {
	if first == second {
		return false
	}
	return homoglyph.Replace(first) == homoglyph.Replace(second) || len([]rune(second)) >= 6 && editDistance1(first, second)
}

func mixedScript(text string) bool {
	latin, other := false, false
	for _, char := range text {
		if unicode.Is(unicode.Latin, char) {
			latin = true
		} else if unicode.In(char, unicode.Cyrillic, unicode.Greek) {
			other = true
		}
	}
	return latin && other
}

// Suspicious returns the reasons to distrust the sender. An exception of the
// user does not cover a failed sender check, because then it is not that sender.
func (k *Known) Suspicious(msg *Msg) []string {
	if hits(k.rule.Except, msg) && !msg.DMARCFail && !msg.ManyFrom {
		return nil
	}
	why := k.reasons(msg)
	if hits(k.rule.Also, msg) {
		why = append(why, "On your list")
	}
	return why
}

// fakeOf finds the brand that a domain label imitates.
var fakeOf = memo.Of(func(sld string) (fake string) {
	for brand, own := range brands {
		if own[sld] {
			return ""
		}
		if (fake == "" || brand < fake) && (lookalike(sld, brand) || containsPart(sld, brand)) {
			fake = brand
		}
	}
	return
})

func (k *Known) reasons(msg *Msg) []string {
	var why []string
	add := func(found bool, text string) {
		if found {
			why = append(why, text)
		}
	}
	dom := Domain(msg.Sender())
	add(msg.ManyFrom || !strings.Contains(msg.Sender(), "@"), "The sender address is not readable or there is more than one")
	add(msg.DMARCFail, "The sender check of the mail server failed (DMARC)")
	// Providers make mistakes, so their flag needs a second sign.
	add(msg.SpamFlag && k.domains[msg.Kind][dom] < knownMin, "The mail provider calls it spam, and this sender is new")
	shown := addrInName.FindString(msg.FromName)
	add(shown != "" && Domain(strings.ToLower(shown)) != dom, "The name shows a different address: "+shown)
	add(mixedScript(label(dom)), "The domain mixes two alphabets")
	why = append(why, k.fakes(msg, dom)...)
	best := k.usualDomain(msg, dom)
	add(best != "", "The same name normally writes from "+best)
	found := k.scam(msg)
	add(found != nil, "Looks like a scam: "+strings.Join(found, ", "))
	return why
}

// fakes compares the domain with brands and with the domains that the user knows.
func (k *Known) fakes(msg *Msg, dom string) (why []string) {
	sld := label(dom)
	if fake := fakeOf(sld); fake != "" {
		return []string{"The domain " + dom + " looks like " + fake}
	}
	if first := brandIn(msg.FromName); first != "" && !brands[first][sld] && !relays(msg.Sender()) && !strings.Contains(fold(msg.FromName), "via "+sld) {
		why = append(why, "The name says "+first+", but the domain is "+dom)
	}
	if best := k.best(k.domains[msg.Kind], msg, dom, func(domain string) bool { return lookalike(sld, label(domain)) }); best != "" {
		why = append(why, "The domain "+dom+" looks like "+best)
	}
	return why
}

// usualDomain is another domain that writes with the same name much more often.
func (k *Known) usualDomain(msg *Msg, dom string) string {
	sld := label(dom)
	return k.best(k.names[msg.Kind][fold(msg.FromName)], msg, dom, func(domain string) bool {
		return domain != dom && label(domain) != sld && !sameBrand(label(domain), sld)
	})
}

// best is the first well-known domain that fits and that writes much more often than this one.
func (k *Known) best(counts map[string]int, msg *Msg, dom string, fits func(string) bool) (best string) {
	rare := k.domains[msg.Kind][dom] * knownMin
	for domain, number := range counts {
		if number >= knownMin && rare < number && (best == "" || domain < best) && fits(domain) {
			best = domain
		}
	}
	return best
}

func containsPart(sld, brand string) bool {
	parts := strings.Split(sld, "-")
	for _, part := range parts {
		if len(parts) > 1 && (part == brand || lookalike(part, brand) && len(brand) >= 6) {
			return true
		}
	}
	return false
}
