// Package pattern turns subjects into templates and groups look-alikes.
package pattern

import (
	"errors"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/403-html/sheaf/internal/memo"
)

const (
	Masked = "*" // a number, date, hash, ID, branch or link
	Any    = "?" // a word that differs between merged subjects

	Rest = "**" // any number of words, also none

	// Others takes the mails of a sender that fit no pattern of their own.
	Others = Any + " " + Rest

	MinMessages = 3
	MinFixed    = 2
)

var (
	replyPrefix = regexp.MustCompile(`^\s*(re|fwd?|aw|wg|odp|pd|sv|tr)(\[\d+\])?\s*:\s*`)
	spamTag     = regexp.MustCompile(`^\s*(\[[^\]]{0,12}(spam|junk)[^\]]{0,12}\]|\*+\s*(spam|junk)\s*\*+|\{\s*(spam|junk)\??\s*\}|<\s*spam\s*>|(spam|junk)\s*:)\s*`)
	link        = regexp.MustCompile(`(https?://|www\.)\S+`)
	branch      = regexp.MustCompile(`^(feat|feature|features|fix|bugfix|hotfix|chore|docs|misc|refactor|test|tests|ci|build|perf|style|release|releases|renovate|dependabot|claude|revert|origin|refs|user|users)/\S+$`)
	hexWord     = regexp.MustCompile(`^[a-f]{7,40}$`)
	handle      = regexp.MustCompile(`^([ur]/|@)[\p{L}\d_.-]+$`) // Reddit users and subs, @names
	weekday     = set(`monday tuesday wednesday thursday friday saturday sunday montag dienstag mittwoch donnerstag freitag samstag sonntag poniedziałek wtorek środa czwartek piątek sobota niedziela`)
	month       = set(`january february april june july august september october november december januar februar märz juni juli oktober dezember styczeń luty marzec kwiecień czerwiec lipiec sierpień wrzesień październik listopad grudzień stycznia lutego marca kwietnia maja czerwca lipca sierpnia września października listopada grudnia`)
	// These are also normal words, so they count as dates only next to a number.
	datePart = set(`jan feb mar march apr may mai maj jun jul aug sep sept oct okt nov dec dez mon tue tues wed thu thur thurs fri sat sun am pm uhr utc gmt cet cest est pst st nd rd th`)
	trunk    = set(`main master develop trunk`)
	keep     = set(`2fa`)
)

// Signal words change the meaning of a mail, so they never merge.
var signalWords = set(`fail fails error errors pass passes passed ok broken fixed urgent asap important
 due overdue alert alerts critical fatal warning down outage recovered resolved reopened closed merged open opened
 action required expire expires expired expiring cancel canceled cancelled approved rejected declined denied accepted
 refund refunded blocked suspended locked final reminder deadline contract code login 2fa mfa otp not no never
 nicht kein keine wichtig fällig frist vertrag storniert abgelehnt genehmigt gesperrt fehler warnung anmeldung
 nie brak ważne pilne pilny pilna błąd błędy umowa termin odrzucono anulowano zatwierdzono zablokowano logowanie`)

var signalStems = []string{
	"fail", "success", "succeed", "unsuccess", "invoice", "payment", "password", "secur", "verif", "urgen", "cancell", "terminat",
	"fehlgeschlag", "erfolgreich", "dringend", "rechnung", "zahlung", "mahnung", "passwor", "kennwort", "sicherheit", "kündig", "bestätig",
	"faktur", "płatnoś", "hasł", "bezpiecze", "nieuda", "udan", "zaleg", "wypowiedz", "weryfik", "potwierd",
}

func set(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// Signal reports whether a token contains a signal word.
func Signal(tok string) bool { return signalPart(tok) != "" }

func signalPart(tok string) string {
	for _, w := range strings.FieldsFunc(tok, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		w = strings.TrimFunc(w, func(r rune) bool { return unicode.IsDigit(r) && !keep[w] })
		if signalWords[w] {
			return w
		}
		for _, s := range signalStems {
			if strings.HasPrefix(w, s) {
				return w
			}
		}
	}
	return ""
}

// SpamTag reports a mark that a mail server put in the subject.
func SpamTag(subject string) bool { return Clean(subject) != clean(subject, false) }

// IsReply reports a prefix such as "Re:".
func IsReply(subject string) bool { return replyPrefix.MatchString(strings.ToLower(subject)) }

// Clean lowercases the subject and removes reply prefixes and spam tags.
func Clean(subject string) string { return cleaned(subject) }

var cleaned = memo.Of(func(s string) string { return clean(s, true) })

func clean(subject string, untag bool) string {
	s := strings.ToLower(norm.NFKC.String(subject))
	for {
		t := replyPrefix.ReplaceAllString(s, "")
		if untag {
			t = spamTag.ReplaceAllString(t, "")
		}
		if t == s {
			return s
		}
		s = t
	}
}

// Parse returns the template of a subject.
func Parse(subject string) []string {
	toks, _ := parse(subject)
	return toks
}

// part is the text behind one token. The kind is empty for a normal word.
type part struct{ text, kind string }

const linkMark = "\uE000" // marks the place of a link

func parse(subject string) ([]string, []part) {
	var links []string
	s := link.ReplaceAllStringFunc(strings.ReplaceAll(Clean(subject), linkMark, ""), func(l string) string {
		links = append(links, l)
		return " 0" + linkMark + " "
	})
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(`:,;()[]{}|"<>„“”«»!?*=·•`, r)
	})
	var toks []string
	var parts []part
	add := func(tok, text, kind string) { toks, parts = append(toks, tok), append(parts, part{text, kind}) }
	for _, f := range fields {
		if strings.Contains(f, linkMark) {
			add(Masked, links[0], "link")
			links = links[1:]
			continue
		}
		// A name can contain any word, so signal words do not count here.
		if handle.MatchString(strings.Trim(f, "/.'_-")) {
			add(Masked, f, "name")
			continue
		}
		f = strings.TrimFunc(f, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		switch {
		case f == "":
		case keep[f]:
			add(f, f, "")
		case branch.MatchString(f), trunk[f]:
			add(Masked, f, "branch")
		case hexWord.MatchString(f):
			add(Masked, f, "id")
		case weekday[f], month[f]:
			add(Masked, f, "date")
		case strings.ContainsFunc(f, unicode.IsDigit):
			add(Masked, f, digits(f))
			// "build-42-failed" must not hide "failed".
			if w := signalPart(f); w != "" {
				add(w, w, "")
			}
		default:
			add(f, f, "")
		}
	}
	for i := range toks {
		if datePart[toks[i]] && (i > 0 && toks[i-1] == Masked || i+1 < len(toks) && toks[i+1] == Masked) {
			toks[i], parts[i].kind = Masked, "date"
		}
	}
	n := 0
	for i, t := range toks {
		if t == Masked && n > 0 && toks[n-1] == Masked {
			parts[n-1] = part{parts[n-1].text + " " + parts[i].text, join(parts[n-1].kind, parts[i].kind)}
			continue
		}
		toks[n], parts[n] = t, parts[i]
		n++
	}
	return toks[:n], parts[:n]
}

var (
	dateLike   = regexp.MustCompile(`^(\d{1,4}[./-]\d{1,2}([./-]\d{1,4})?|\d{1,2}(st|nd|rd|th))$`)
	numberLike = regexp.MustCompile(`^\d[\d.,']*(%|\p{L}{1,3})?$`) // also 20zł and 7min
)

func digits(f string) string {
	switch {
	case dateLike.MatchString(f) && strings.Count(f, ".") != 1:
		return "date"
	case numberLike.MatchString(f):
		return "number"
	}
	return "id"
}

// join finds one kind for two values. A date often has numbers around it.
func join(a, b string) string {
	number := func(k string) bool { return k == "number" }
	switch {
	case a == b || a == "":
		return b
	case a == "date" && number(b) || b == "date" && number(a):
		return "date"
	case a == "id" && number(b) || b == "id" && number(a):
		return "id"
	case a == "branch" && (b == "id" || number(b)) || b == "branch" && (a == "id" || number(a)):
		return "branch" // a branch and its commit
	}
	return "value"
}

// Hole tells what stands at a changing place of a pattern.
type Hole struct {
	Kind     string   `json:"kind"` // number, date, name, link, branch, id, value, word or text
	Examples []string `json:"examples"`
}

// Holes describes the changing places of a pattern, in order, from real subjects.
func Holes(template []string, subjects []string) []Hole {
	if strings.Join(template, " ") == Others {
		template = []string{Rest} // examples show the whole subject
	}
	at := map[int]*Hole{}
	out := []Hole{}
	for i, w := range template {
		if k := map[string]string{Masked: "", Any: "word", Rest: "text"}[w]; k != "" || w == Masked {
			at[i] = &Hole{k, []string{}}
		}
	}
	for _, s := range subjects {
		toks, parts := parse(s)
		where := align(template, toks, func(string) bool { return false })
		for i, h := range at {
			from, to := i, i+1
			if where != nil {
				from, to = where[i], where[i+1]
			}
			if from >= len(parts) || from == to {
				continue
			}
			text := parts[from].text
			if template[i] == Masked {
				h.Kind = join(h.Kind, parts[from].kind)
			}
			for _, p := range parts[from+1 : min(to, len(parts))] {
				text += " " + p.text
			}
			if r := []rune(text); len(r) > 32 {
				text = string(r[:31]) + "…"
			}
			if len(h.Examples) < 3 && !slices.Contains(h.Examples, text) {
				h.Examples = append(h.Examples, text)
			}
		}
	}
	for i := range template {
		if h := at[i]; h != nil {
			if h.Kind == "" {
				h.Kind = "value"
			}
			out = append(out, *h)
		}
	}
	return out
}

// Fixed counts the words that identify a template.
func Fixed(t []string) int {
	n := 0
	for _, w := range t {
		if w != Masked && w != Any && w != Rest && len([]rune(w)) >= 2 {
			n++
		}
	}
	return n
}

// Match reports whether subject tokens fit a template.
func Match(template, toks []string) bool { return match(template, toks, Signal) }

// MatchSpam also accepts signal words. In spam, "invoice" is no reason to keep a mail.
func MatchSpam(template, toks []string) bool {
	return match(template, toks, func(string) bool { return false })
}

func match(template, toks []string, keep func(string) bool) bool {
	return align(template, toks, keep) != nil
}

// align returns where the text of each template word starts, plus the end. It is nil if
// the subject does not fit. "**" takes as few words as possible, and never a signal word.
func align(template, toks []string, keep func(string) bool) []int {
	at := make([]int, len(template)+1)
	var walk func(i, j int) bool
	walk = func(i, j int) bool {
		at[i] = j
		if i == len(template) {
			return j == len(toks)
		}
		if template[i] == Rest {
			for k := j; ; k++ {
				if walk(i+1, k) {
					at[i] = j
					return true
				}
				if k == len(toks) || keep(toks[k]) {
					return false
				}
			}
		}
		return j < len(toks) && (template[i] == toks[j] || template[i] == Any && !keep(toks[j])) && walk(i+1, j+1)
	}
	if !walk(0, 0) {
		return nil
	}
	return at
}

// Valid checks a pattern that the user made.
func Valid(t []string) error {
	if len(t) == 0 || len(t) > 100 {
		return errors.New("The pattern is empty")
	}
	gaps := 0
	for i, w := range t {
		if w == Rest {
			gaps++
			if gaps > 3 || i > 0 && t[i-1] == Rest {
				return errors.New("Use any text at most 3 times, with words between")
			}
		}
	}
	if Fixed(t) == 0 && (len(t) != 1 || t[0] != Rest) {
		return errors.New("Keep at least one word")
	}
	return nil
}

// Covers reports whether a rule for broad makes a rule for narrow useless.
// Rules from older versions can hold names, which are now masked.
func Covers(broad, narrow []string) bool {
	if strings.Join(broad, " ") == Others {
		return false // it takes only what the other patterns leave
	}
	gap := slices.Contains(broad, Rest)
	if gap && slices.Equal(broad, narrow) || !gap && len(broad) != len(narrow) {
		return false
	}
	old := slices.ContainsFunc(narrow, handle.MatchString)
	same := func(b, n string) bool {
		if handle.MatchString(n) {
			n = Masked
		}
		return n != Rest && (b == n || b == Any && !Signal(n) || old && b == Masked && n == Any)
	}
	var walk func(b, n []string) bool
	walk = func(b, n []string) bool {
		if len(b) == 0 {
			return len(n) == 0
		}
		if b[0] == Rest {
			return walk(b[1:], n) || len(n) > 0 && !Signal(n[0]) && walk(b, n[1:])
		}
		return len(n) > 0 && same(b[0], n[0]) && walk(b[1:], n[1:])
	}
	return walk(broad, narrow)
}

// Merge combines near-matches. At most 1 word in 4 may differ in total.
func Merge(a, b []string) ([]string, bool) {
	if len(a) != len(b) {
		return nil, false
	}
	out := make([]string, len(a))
	diff := 0
	for i := range a {
		out[i] = a[i]
		if a[i] == b[i] && a[i] != Any {
			continue
		}
		if Signal(a[i]) || Signal(b[i]) {
			return nil, false
		}
		out[i] = Any
		diff++
	}
	return out, diff*4 <= len(a) && Fixed(out) >= MinFixed
}

// Cluster is a set of subjects from one sender that share a template.
type Cluster struct {
	Template []string
	Members  []int // indexes into the input
}

// Group clusters the token lists of one sender. The result is deterministic.
func Group(subjects [][]string) []Cluster {
	byKey := map[string]*Cluster{}
	for i, t := range subjects {
		k := strings.Join(t, " ")
		if byKey[k] == nil {
			byKey[k] = &Cluster{Template: t}
		}
		byKey[k].Members = append(byKey[k].Members, i)
	}
	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := len(byKey[keys[i]].Members), len(byKey[keys[j]].Members)
		if a != b {
			return a > b
		}
		return keys[i] < keys[j]
	})
	var out []Cluster
	byLen := map[int][]int{}
next:
	for _, k := range keys {
		c := byKey[k]
		n := len(c.Template)
		for _, i := range byLen[n] {
			if m, ok := Merge(out[i].Template, c.Template); ok {
				out[i].Template = m
				out[i].Members = append(out[i].Members, c.Members...)
				continue next
			}
		}
		byLen[n] = append(byLen[n], len(out))
		out = append(out, *c)
	}
	return out
}

// Typed reads a pattern that a user wrote. The words in known stay as they are.
func Typed(text string, known []string) []string {
	var out []string
	for _, w := range strings.Fields(strings.ToLower(text)) {
		words := []string{w}
		if w != Masked && w != Any && w != Rest && !slices.Contains(known, w) {
			words = Parse(w)
		}
		for _, x := range words {
			if x != Masked && x != Rest || len(out) == 0 || out[len(out)-1] != x {
				out = append(out, x)
			}
		}
	}
	return out
}
