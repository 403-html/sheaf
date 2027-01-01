package classify

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/403-html/sheaf/internal/pattern"
)

const (
	maxBecause = 40
)

// codes are secret, and they say nothing about the reason.
var codes = regexp.MustCompile(`\d{4,}`)

// Because returns what made a mail protected: a word of the subject, or a part
// of the address.
func (p Policy) Because(msg *Msg) string { return p.because(p.Protected(msg), msg) }

// BecauseLocked is the same for Locked.
func (p Policy) BecauseLocked(msg *Msg) string { return p.because(p.Locked(msg), msg) }

func (p Policy) because(why string, msg *Msg) string {
	if (IsOwn(why) || why != "" && msg.Group == why) && !hits(p[why].Also, msg) {
		return "It was in this folder"
	}
	if IsOwn(why) {
		return "On your list"
	}
	for _, rule := range protected {
		if rule.reason == why {
			if hits(p[why].Also, msg) {
				return "On your list"
			}
			return rule.found(msg)
		}
	}
	return ""
}

func (r *rule) found(msg *Msg) string {
	subj := pattern.Clean(msg.Subject)
	local, host, _ := strings.Cut(strings.ToLower(msg.Sender()), "@")
	if word := wholeWord(r.subject, subj); word != "" {
		return word
	}
	if r.domain != nil && (r.domain.MatchString(Domain(msg.Sender())) || r.domain.MatchString(host)) {
		return host
	}
	if r.local != nil && r.local.MatchString(local) {
		return local + "@"
	}
	return ""
}

// wholeWord widens a match to full words: "rekrutacj" becomes "rekrutacja".
func wholeWord(expr *regexp.Regexp, text string) string {
	if expr == nil {
		return ""
	}
	found := expr.FindStringIndex(text)
	if found == nil {
		return ""
	}
	inWord := func(char rune) bool { return unicode.IsLetter(char) || unicode.IsDigit(char) }
	from := found[0]
	for from > 0 {
		char, size := utf8.DecodeLastRuneInString(text[:from])
		if !inWord(char) {
			break
		}
		from -= size
	}
	to := found[1]
	if i := strings.IndexFunc(text[to:], func(char rune) bool { return !inWord(char) }); i >= 0 {
		to += i
	} else {
		to = len(text)
	}
	chars := []rune(strings.Join(strings.Fields(codes.ReplaceAllString(text[from:to], "")), " "))
	if len(chars) > maxBecause {
		return string(chars[:maxBecause-1]) + "…"
	}
	return strings.Trim(string(chars), " :.-")
}
