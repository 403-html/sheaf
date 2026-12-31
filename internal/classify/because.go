package classify

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/403-html/sheaf/internal/pattern"
)

// codes are secret, and they say nothing about the reason.
var codes = regexp.MustCompile(`\d{4,}`)

// Because returns what made a mail protected: a word of the subject, or a part
// of the address.
func (p Policy) Because(m *Msg) string { return p.because(p.Protected(m), m) }

// BecauseLocked is the same for Locked.
func (p Policy) BecauseLocked(m *Msg) string { return p.because(p.Locked(m), m) }

func (p Policy) because(why string, m *Msg) string {
	if (IsOwn(why) || why != "" && m.Group == why) && !hits(p[why].Also, m) {
		return "It was in this folder"
	}
	if IsOwn(why) {
		return "On your list"
	}
	for _, r := range protected {
		if r.reason == why {
			if hits(p[why].Also, m) {
				return "On your list"
			}
			return r.found(m)
		}
	}
	return ""
}

func (r *rule) found(m *Msg) string {
	subj := pattern.Clean(m.Subject)
	local, host, _ := strings.Cut(strings.ToLower(m.Sender()), "@")
	if w := wholeWord(r.subject, subj); w != "" {
		return w
	}
	if r.domain != nil && (r.domain.MatchString(Domain(m.Sender())) || r.domain.MatchString(host)) {
		return host
	}
	if r.local != nil && r.local.MatchString(local) {
		return local + "@"
	}
	return ""
}

// wholeWord widens a match to full words: "rekrutacj" becomes "rekrutacja".
func wholeWord(re *regexp.Regexp, s string) string {
	if re == nil {
		return ""
	}
	at := re.FindStringIndex(s)
	if at == nil {
		return ""
	}
	in := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	from := at[0]
	for from > 0 {
		r, n := utf8.DecodeLastRuneInString(s[:from])
		if !in(r) {
			break
		}
		from -= n
	}
	to := at[1]
	if i := strings.IndexFunc(s[to:], func(r rune) bool { return !in(r) }); i >= 0 {
		to += i
	} else {
		to = len(s)
	}
	w := []rune(strings.Join(strings.Fields(codes.ReplaceAllString(s[from:to], "")), " "))
	if len(w) > 40 {
		return string(w[:39]) + "…"
	}
	return strings.Trim(string(w), " :.-")
}
