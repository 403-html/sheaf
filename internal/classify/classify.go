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

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// Domain returns the registrable domain of an address, in Unicode.
func Domain(addr string) string { return domains(addr) }

var domains = memo.Of(domain)

func domain(addr string) string {
	h := addr[strings.LastIndex(addr, "@")+1:]
	if u, err := idna.ToUnicode(h); err == nil {
		h = u
	}
	if d, err := publicsuffix.EffectiveTLDPlusOne(h); err == nil {
		return d
	}
	return h
}

func label(domain string) string { return strings.SplitN(domain, ".", 2)[0] }

// ---- automated ----

var robotLocal = regexp.MustCompile(`(^|[._+-])(no-?reply|do-?not-?reply|donotreply|notifications?|notify|news|newsletters?|mailer|mailer-daemon|postmaster|alerts?|automated?|bot|jenkins|builds?|ci|updates?|digest|marketing|billing|invoices?|receipts?|orders?|shipping|nicht-?antworten|powiadomieni[ae])([._+-]|\d*$)`)

// Automated reports whether a machine sent the mail.
func Automated(m *Msg) bool {
	a := strings.ToLower(m.Auto)
	if strings.HasPrefix(a, "auto-replied") {
		return false // an out-of-office reply comes from a person
	}
	local, _, _ := strings.Cut(strings.ToLower(m.Sender()), "@")
	if robotLocal.MatchString(local) {
		return true
	}
	if m.ListPost {
		return false // a discussion list carries mail from people
	}
	return m.ListUnsub || strings.HasPrefix(a, "auto-") || strings.HasPrefix(a, "bulk")
}

// ---- protected ----

type rule struct {
	reason          string
	domain, subject *regexp.Regexp
	local           *regexp.Regexp
}

var protected = []rule{
	{"Security", nil, regexp.MustCompile(`(password|passwor|passcode|kennwort|hasł|(verification|login|log-in|security|access|recovery|confirmation|sign-in|one-time) ?codes?|\botp\b|\b2fa\b|\bmfa\b|two-factor|zwei-faktor|one-time|new (sign-?in|login|device)|sign-?in attempt|log-?in attempt|unusual (activity|sign)|verify your|confirm your (e-?mail|account|identity)|ssh key|access token|magic link|(anmelde|bestätigungs|sicherheits|zugangs)-?code|neue anmeldung|neues gerät|kod (weryfik|logow|dostęp|bezpiecz|potwierdz|zabezpiecz)|nowe logowanie|now(e|ego|ym) urządzeni|(wykryto|nowe) logowani|(zalogowano|zalogowania) się|\b\d{4,8}\b[^\d]{0,20}\b(code|kod)\b|\b(code|kod)\b[^\d]{0,20}\b\d{4,8}\b)`), nil},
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
	for i, r := range protected {
		if r.subject != nil && r.subject.MatchString(subj) ||
			r.domain != nil && (r.domain.MatchString(dom) || r.domain.MatchString(host)) ||
			r.local != nil && r.local.MatchString(local) {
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
func NewKnown(msgs []*Msg, p Policy, own ...string) *Known {
	k := &Known{map[string]map[string]int{}, map[string]map[string]map[string]int{}, p["Suspicious"], map[string]map[string]int{}, nil, map[string]bool{}}
	for _, a := range own {
		if tld := a[strings.LastIndex(a, ".")+1:]; len(tld) == 2 {
			k.home[strings.ToLower(tld)] = true
		}
		if local, _, _ := strings.Cut(strings.ToLower(a), "@"); len(local) >= 5 && !Service(a) {
			k.me = append(k.me, local)
		}
	}
	for _, m := range msgs {
		if k.domains[m.Kind] == nil {
			k.domains[m.Kind] = map[string]int{}
			k.names[m.Kind] = map[string]map[string]int{}
			k.addrs[m.Kind] = map[string]int{}
		}
		d := Domain(m.Sender())
		k.domains[m.Kind][d]++
		k.addrs[m.Kind][m.Sender()]++
		if n := fold(m.FromName); n != "" && Automated(m) {
			if k.names[m.Kind][n] == nil {
				k.names[m.Kind][n] = map[string]int{}
			}
			k.names[m.Kind][n][d]++
		}
	}
	return k
}

// relays reports a service that writes for other companies under their names.
func relays(addr string) bool {
	_, host, _ := strings.Cut(strings.ToLower(addr), "@")
	return hiders[host] || host == "allegromail.pl" || protected[1].domain.MatchString(Domain(addr))
}

func sameBrand(a, b string) bool {
	for _, own := range brands {
		if own[a] && own[b] {
			return true
		}
	}
	return false
}

func fold(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(norm.NFKC.String(s))), " ")
}

var (
	homoglyph = strings.NewReplacer(
		"а", "a", "е", "e", "о", "o", "р", "p", "с", "c", "у", "y", "х", "x", "і", "i", "ѕ", "s", "ј", "j", "ԁ", "d", "ӏ", "l", "һ", "h", "к", "k", "м", "m", "т", "t", "в", "b", "н", "h",
		"α", "a", "ο", "o", "ρ", "p", "ν", "v", "ι", "i", "κ", "k", "τ", "t", "ε", "e",
		"0", "o", "1", "l", "3", "e", "5", "s", "rn", "m", "vv", "w", "-", "")
	addrInName = regexp.MustCompile(`[^\s<>"'(]+@([\p{L}\d-]+\.)+\p{L}{2,}`)
)

func editDistance1(a, b string) bool {
	x, y := []rune(a), []rune(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	if len(y)-len(x) > 1 {
		return false
	}
	i := 0
	for i < len(x) && x[i] == y[i] {
		i++
	}
	if len(x) == len(y) {
		if i == len(x) {
			return false
		}
		swap := i+1 < len(x) && x[i] == y[i+1] && x[i+1] == y[i] && string(x[i+2:]) == string(y[i+2:])
		return swap || string(x[i+1:]) == string(y[i+1:])
	}
	return string(x[i:]) == string(y[i+1:])
}

func lookalike(a, b string) bool {
	if a == b {
		return false
	}
	return homoglyph.Replace(a) == homoglyph.Replace(b) || len([]rune(b)) >= 6 && editDistance1(a, b)
}

func mixedScript(s string) bool {
	latin, other := false, false
	for _, r := range s {
		if unicode.Is(unicode.Latin, r) {
			latin = true
		} else if unicode.In(r, unicode.Cyrillic, unicode.Greek) {
			other = true
		}
	}
	return latin && other
}

// Suspicious returns the reasons to distrust the sender. An exception of the
// user does not cover a failed sender check, because then it is not that sender.
func (k *Known) Suspicious(m *Msg) []string {
	if hits(k.rule.Except, m) && !m.DMARCFail && !m.ManyFrom {
		return nil
	}
	why := k.reasons(m)
	if hits(k.rule.Also, m) {
		why = append(why, "On your list")
	}
	return why
}

// fakeOf finds the brand that a domain label imitates.
var fakeOf = memo.Of(func(sld string) (fake string) {
	for b, own := range brands {
		if own[sld] {
			return ""
		}
		if (fake == "" || b < fake) && (lookalike(sld, b) || containsPart(sld, b)) {
			fake = b
		}
	}
	return
})

func (k *Known) reasons(m *Msg) []string {
	var why []string
	if m.ManyFrom || !strings.Contains(m.Sender(), "@") {
		why = append(why, "The sender address is not readable or there is more than one")
	}
	if m.DMARCFail {
		why = append(why, "The sender check of the mail server failed (DMARC)")
	}
	dom := Domain(m.Sender())
	sld := label(dom)
	// Providers make mistakes, so their flag needs a second sign.
	if m.SpamFlag && k.domains[m.Kind][dom] < knownMin {
		why = append(why, "The mail provider calls it spam, and this sender is new")
	}
	if a := addrInName.FindString(m.FromName); a != "" && Domain(strings.ToLower(a)) != dom {
		why = append(why, "The name shows a different address: "+a)
	}
	if mixedScript(sld) {
		why = append(why, "The domain mixes two alphabets")
	}
	fake := fakeOf(sld)
	name := fold(m.FromName)
	if fake != "" {
		why = append(why, "The domain "+dom+" looks like "+fake)
	} else {
		if first := brandIn(m.FromName); first != "" && !brands[first][sld] && !relays(m.Sender()) && !strings.Contains(name, "via "+sld) {
			why = append(why, "The name says "+first+", but the domain is "+dom)
		}
		doms := k.domains[m.Kind]
		best := ""
		for d, n := range doms {
			if n >= knownMin && doms[dom]*knownMin < n && lookalike(sld, label(d)) && (best == "" || d < best) {
				best = d
			}
		}
		if best != "" {
			why = append(why, "The domain "+dom+" looks like "+best)
		}
	}
	best := ""
	for d, n := range k.names[m.Kind][name] {
		if d != dom && label(d) != sld && !sameBrand(label(d), sld) && n >= knownMin && k.domains[m.Kind][dom]*knownMin < n && (best == "" || d < best) {
			best = d
		}
	}
	if best != "" {
		why = append(why, "The same name normally writes from "+best)
	}
	if s := k.scam(m); s != nil {
		why = append(why, "Looks like a scam: "+strings.Join(s, ", "))
	}
	return why
}

func containsPart(sld, brand string) bool {
	parts := strings.Split(sld, "-")
	for _, p := range parts {
		if len(parts) > 1 && (p == brand || lookalike(p, brand) && len(brand) >= 6) {
			return true
		}
	}
	return false
}
