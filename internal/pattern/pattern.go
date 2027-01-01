// Package pattern turns subjects into templates and groups look-alikes.
package pattern

import (
	"cmp"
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
	maxExample  = 32 // letters of one example
	maxExamples = 3
	kindDate    = "date"
	kindBranch  = "branch"
	kindID      = "id"
	kindNumber  = "number"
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

func set(text string) map[string]bool {
	found := map[string]bool{}
	for _, word := range strings.Fields(text) {
		found[word] = true
	}
	return found
}

// Signal reports whether a token contains a signal word.
func Signal(tok string) bool { return signalPart(tok) != "" }

func signalPart(tok string) string {
	for _, word := range strings.FieldsFunc(tok, func(char rune) bool { return !unicode.IsLetter(char) && !unicode.IsDigit(char) }) {
		word = strings.TrimFunc(word, func(char rune) bool { return unicode.IsDigit(char) && !keep[word] })
		if signalWords[word] {
			return word
		}
		for _, stem := range signalStems {
			if strings.HasPrefix(word, stem) {
				return word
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

var cleaned = memo.Of(func(text string) string { return clean(text, true) })

func clean(subject string, untag bool) string {
	text := strings.ToLower(norm.NFKC.String(subject))
	for {
		bare := replyPrefix.ReplaceAllString(text, "")
		if untag {
			bare = spamTag.ReplaceAllString(bare, "")
		}
		if bare == text {
			return text
		}
		text = bare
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
	hidden := link.ReplaceAllStringFunc(strings.ReplaceAll(Clean(subject), linkMark, ""), func(line string) string {
		links = append(links, line)
		return " 0" + linkMark + " "
	})
	fields := strings.FieldsFunc(hidden, func(char rune) bool {
		return unicode.IsSpace(char) || strings.ContainsRune(`:,;()[]{}|"<>„“”«»!?*=·•`, char)
	})
	var toks []string
	var parts []part
	for _, field := range fields {
		if strings.Contains(field, linkMark) {
			toks, parts = append(toks, Masked), append(parts, part{links[0], "link"})
			links = links[1:]
			continue
		}
		tok, kind, signal := token(&field)
		if tok == "" {
			continue
		}
		toks, parts = append(toks, tok), append(parts, part{field, kind})
		if signal != "" {
			toks, parts = append(toks, signal), append(parts, part{signal, ""})
		}
	}
	for i := range toks {
		if datePart[toks[i]] && (i > 0 && toks[i-1] == Masked || i+1 < len(toks) && toks[i+1] == Masked) {
			toks[i], parts[i].kind = Masked, kindDate
		}
	}
	return merge(toks, parts)
}

// token masks a changing word and tells its kind. It trims the word. A signal is a fixed word inside of it.
func token(field *string) (tok, kind, signal string) {
	// A name can contain any word, so signal words do not count here.
	if handle.MatchString(strings.Trim(*field, "/.'_-")) {
		return Masked, "name", ""
	}
	*field = strings.TrimFunc(*field, func(char rune) bool { return !unicode.IsLetter(char) && !unicode.IsDigit(char) })
	word := *field
	switch {
	case word == "" || keep[word]:
		return word, "", ""
	case branch.MatchString(word), trunk[word]:
		return Masked, kindBranch, ""
	case hexWord.MatchString(word):
		return Masked, kindID, ""
	case weekday[word], month[word]:
		return Masked, kindDate, ""
	case strings.ContainsFunc(word, unicode.IsDigit):
		return Masked, digits(word), signalPart(word) // "build-42-failed" must not hide "failed"
	}
	return word, "", ""
}

// merge makes one place of masked words in a row.
func merge(toks []string, parts []part) ([]string, []part) {
	count := 0
	for i, tok := range toks {
		if tok == Masked && count > 0 && toks[count-1] == Masked {
			parts[count-1] = part{parts[count-1].text + " " + parts[i].text, join(parts[count-1].kind, parts[i].kind)}
			continue
		}
		toks[count], parts[count] = tok, parts[i]
		count++
	}
	return toks[:count], parts[:count]
}

var (
	dateLike   = regexp.MustCompile(`^(\d{1,4}[./-]\d{1,2}([./-]\d{1,4})?|\d{1,2}(st|nd|rd|th))$`)
	numberLike = regexp.MustCompile(`^\d[\d.,']*(%|\p{L}{1,3})?$`) // also 20zł and 7min
)

func digits(field string) string {
	switch {
	case dateLike.MatchString(field) && strings.Count(field, ".") != 1:
		return kindDate
	case numberLike.MatchString(field):
		return kindNumber
	}
	return kindID
}

// join finds one kind for two values. A date often has numbers around it.
func join(first, second string) string {
	if first == "" || first == second {
		return second
	}
	// The stronger kind comes first: a branch and its commit are a branch.
	for _, strong := range []string{kindDate, kindBranch, kindID} {
		weak := second
		if second == strong {
			weak = first
		} else if first != strong {
			continue
		}
		if weak == kindNumber || strong == kindBranch && weak == kindID {
			return strong
		}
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
	var places []int
	out := []Hole{}
	for i, word := range template {
		if kind, changes := map[string]string{Masked: "", Any: "word", Rest: "text"}[word]; changes {
			places, out = append(places, i), append(out, Hole{kind, []string{}})
		}
	}
	for _, subject := range subjects {
		toks, parts := parse(subject)
		where := align(template, toks, func(string) bool { return false })
		for i, place := range places {
			from, to := place, place+1
			if where != nil {
				from, to = where[place], where[place+1]
			}
			if from < len(parts) && from != to {
				out[i].add(parts[from:min(to, len(parts))], template[place] == Masked)
			}
		}
	}
	for i := range out {
		out[i].Kind = cmp.Or(out[i].Kind, "value")
	}
	return out
}

// add puts a real value in the list of examples.
func (h *Hole) add(parts []part, isMasked bool) {
	if isMasked {
		h.Kind = join(h.Kind, parts[0].kind)
	}
	texts := make([]string, len(parts))
	for i, part := range parts {
		texts[i] = part.text
	}
	text := strings.Join(texts, " ")
	if chars := []rune(text); len(chars) > maxExample {
		text = string(chars[:maxExample-1]) + "…"
	}
	if len(h.Examples) < maxExamples && !slices.Contains(h.Examples, text) {
		h.Examples = append(h.Examples, text)
	}
}

// Fixed counts the words that identify a template.
func Fixed(words []string) int {
	count := 0
	for _, word := range words {
		if word != Masked && word != Any && word != Rest && len([]rune(word)) >= 2 {
			count++
		}
	}
	return count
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
	places := make([]int, len(template)+1)
	var walk func(i, pos int) bool
	walk = func(i, pos int) bool {
		places[i] = pos
		if i == len(template) {
			return pos == len(toks)
		}
		if template[i] == Rest {
			for next := pos; ; next++ {
				if walk(i+1, next) {
					places[i] = pos
					return true
				}
				if next == len(toks) || keep(toks[next]) {
					return false
				}
			}
		}
		return pos < len(toks) && (template[i] == toks[pos] || template[i] == Any && !keep(toks[pos])) && walk(i+1, pos+1)
	}
	if !walk(0, 0) {
		return nil
	}
	return places
}

// Valid checks a pattern that the user made.
func Valid(words []string) error {
	if len(words) == 0 || len(words) > 100 {
		return errors.New("The pattern is empty")
	}
	gaps := 0
	for i, word := range words {
		if word == Rest {
			gaps++
			if gaps > 3 || i > 0 && words[i-1] == Rest {
				return errors.New("Use any text at most 3 times, with words between")
			}
		}
	}
	if Fixed(words) == 0 && (len(words) != 1 || words[0] != Rest) {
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
	return covers(broad, narrow, slices.ContainsFunc(narrow, handle.MatchString))
}

func covers(broad, narrow []string, isOld bool) bool {
	if len(broad) == 0 {
		return len(narrow) == 0
	}
	if broad[0] == Rest {
		return covers(broad[1:], narrow, isOld) || len(narrow) > 0 && !Signal(narrow[0]) && covers(broad, narrow[1:], isOld)
	}
	return len(narrow) > 0 && coversWord(broad[0], narrow[0], isOld) && covers(broad[1:], narrow[1:], isOld)
}

func coversWord(broad, narrow string, isOld bool) bool {
	if handle.MatchString(narrow) {
		narrow = Masked
	}
	if narrow == Rest {
		return false
	}
	return broad == narrow || broad == Any && !Signal(narrow) || isOld && broad == Masked && narrow == Any
}

// Merge combines near-matches. At most 1 word in 4 may differ in total.
func Merge(first, other []string) ([]string, bool) {
	if len(first) != len(other) {
		return nil, false
	}
	out := make([]string, len(first))
	diff := 0
	for i := range first {
		out[i] = first[i]
		if first[i] == other[i] && first[i] != Any {
			continue
		}
		if Signal(first[i]) || Signal(other[i]) {
			return nil, false
		}
		out[i] = Any
		diff++
	}
	return out, diff*4 <= len(first) && Fixed(out) >= MinFixed
}

// Cluster is a set of subjects from one sender that share a template.
type Cluster struct {
	Template []string
	Members  []int // indexes into the input
}

// Group clusters the token lists of one sender. The result is deterministic.
func Group(subjects [][]string) []Cluster {
	byKey := map[string]*Cluster{}
	for i, words := range subjects {
		key := strings.Join(words, " ")
		if byKey[key] == nil {
			byKey[key] = &Cluster{Template: words}
		}
		byKey[key].Members = append(byKey[key].Members, i)
	}
	keys := make([]string, 0, len(byKey))
	for key := range byKey {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, other int) bool {
		first, second := len(byKey[keys[i]].Members), len(byKey[keys[other]].Members)
		if first != second {
			return first > second
		}
		return keys[i] < keys[other]
	})
	var out []Cluster
	byLen := map[int][]int{}
next:
	for _, key := range keys {
		cluster := byKey[key]
		size := len(cluster.Template)
		for _, i := range byLen[size] {
			if merged, ok := Merge(out[i].Template, cluster.Template); ok {
				out[i].Template = merged
				out[i].Members = append(out[i].Members, cluster.Members...)
				continue next
			}
		}
		byLen[size] = append(byLen[size], len(out))
		out = append(out, *cluster)
	}
	return out
}

// Typed reads a pattern that a user wrote. The words in known stay as they are.
func Typed(text string, known []string) []string {
	var out []string
	for _, word := range strings.Fields(strings.ToLower(text)) {
		words := []string{word}
		if word != Masked && word != Any && word != Rest && !slices.Contains(known, word) {
			words = Parse(word)
		}
		for _, typed := range words {
			if typed != Masked && typed != Rest || len(out) == 0 || out[len(out)-1] != typed {
				out = append(out, typed)
			}
		}
	}
	return out
}
