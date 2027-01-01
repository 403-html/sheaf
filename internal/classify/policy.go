package classify

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/403-html/sheaf/internal/memo"
	"github.com/403-html/sheaf/internal/pattern"
)

// Builtin is one built-in rule with the changes of the user.
// The zero value is the default.
type Builtin struct {
	Off    bool     `json:"off"`
	Also   []string `json:"also"`            // senders, domains or subject words to add
	Except []string `json:"except"`          // the same, to ignore
	Auto   bool     `json:"auto,omitempty"`  // the group also takes mail that only looks like it
	Title  string   `json:"title,omitempty"` // a name from the user
	Icon   string   `json:"icon,omitempty"`
}

func (b Builtin) IsDefault() bool {
	return !b.Off && !b.Auto && len(b.Also) == 0 && len(b.Except) == 0 && b.Title == "" && b.Icon == ""
}

// Policy holds the changed rules by name. A missing name means the default.
type Policy map[string]Builtin

// Builtins lists the rule names in the order of the page.
// The groups with rules of their own in the code.
const (
	NamePeople     = "People"
	NameSecurity   = "Security"
	NameSuspicious = "Suspicious"
	NameStarred    = "Starred"
)

var Builtins = []string{NamePeople, NameSecurity, "HR", "Bank", "Health", "Government", "School", NameSuspicious, NameStarred}

// Own groups of the user have the names own1, own2 and so on.
var ownName = regexp.MustCompile(`^own\d{1,6}$`)

func IsOwn(name string) bool { return ownName.MatchString(name) }

// Named reports whether the user can change the name and the icon.
func Named(name string) bool {
	return IsOwn(name) || slices.ContainsFunc(protected, func(check rule) bool { return check.reason == name })
}

func (p Policy) own() []string {
	var out []string
	for name := range p {
		if IsOwn(name) {
			out = append(out, name)
		}
	}
	slices.SortFunc(out, func(first, second string) int {
		return cmp.Or(cmp.Compare(len(first), len(second)), cmp.Compare(first, second))
	})
	return out
}

// Names lists all rules in the order of the page. Own groups follow the built-in ones.
func (p Policy) Names() []string {
	return slices.Insert(slices.Clone(Builtins), slices.Index(Builtins, NameSuspicious), p.own()...)
}

func (p Policy) Has(name string) bool { return slices.Contains(p.Names(), name) }

// Title is the name for a message.
func (p Policy) Title(name string) string { return cmp.Or(p[name].Title, name) }

var senderEntry = regexp.MustCompile(`^([^\s@]+@)?[\p{L}\d-]+(\.[\p{L}\d-]+)+$`)

// Check cleans the entries and refuses changes that the rule can not have.
func (b *Builtin) Check(name string) error {
	if !IsOwn(name) && !slices.Contains(Builtins, name) {
		return errors.New("Unknown rule")
	}
	if name == NameSuspicious && b.Off {
		return errors.New("Suspicious can not be off")
	}
	for _, list := range []*[]string{&b.Also, &b.Except} {
		out := []string{}
		for _, entry := range *list {
			entry = strings.TrimPrefix(fold(entry), "@")
			if entry == "" || slices.Contains(out, entry) {
				continue
			}
			if name == NameStarred {
				return errors.New("Starred has no list")
			}
			if (name == NamePeople || name == NameSuspicious) && !senderEntry.MatchString(entry) {
				return errors.New("Enter an address or a domain")
			}
			if utf8.RuneCountInString(entry) < 3 || len(entry) > 200 {
				return errors.New("Use at least 3 characters")
			}
			out = append(out, entry)
		}
		*list = out
	}
	return nil
}

var isSender = memo.Of(senderEntry.MatchString)

// hits reports whether an entry matches the sender or the subject.
func hits(list []string, msg *Msg) bool {
	if len(list) == 0 {
		return false
	}
	real := msg.Hidden()
	return hitsAs(list, msg, msg.FromAddr) || real != "" && hitsAs(list, msg, real)
}

func hitsAs(list []string, msg *Msg, addr string) bool {
	addr = strings.ToLower(addr)
	host := addr[strings.LastIndex(addr, "@")+1:]
	subj := pattern.Clean(msg.Subject)
	for _, entry := range list {
		switch {
		case !isSender(entry):
			if hasWord(subj, entry) {
				return true
			}
		case strings.Contains(entry, "@"):
			if addr == entry {
				return true
			}
		case host == entry || strings.HasSuffix(host, "."+entry):
			return true
		}
	}
	return false
}

// hasWord finds a word start, so "bank" does not match "databank".
func hasWord(text, word string) bool {
	for from := 0; ; {
		i := strings.Index(text[from:], word)
		if i < 0 {
			return false
		}
		char, _ := utf8.DecodeLastRuneInString(text[:from+i])
		if from+i == 0 || !unicode.IsLetter(char) && !unicode.IsDigit(char) {
			return true
		}
		from += i + len(word)
	}
}

// Protected returns the protected group of a mail, or "". Only the user fills
// a group, unless Auto is on.
func (p Policy) Protected(msg *Msg) string { return p.find(msg, false) }

// Locked returns why a rule must not move a mail, or "". Mail that only looks
// like a protected kind is also locked.
func (p Policy) Locked(msg *Msg) string { return p.find(msg, true) }

func (p Policy) find(msg *Msg, guess bool) string {
	if Named(msg.Group) && p.takes(msg.Group, msg) {
		if _, isKnown := p[msg.Group]; isKnown {
			return msg.Group
		}
	}
	looks := look{msg: msg}
	for i, rule := range protected {
		if p.takes(rule.reason, msg) && (hits(p[rule.reason].Also, msg) || (guess || p[rule.reason].Auto) && looks.like(i)) {
			return rule.reason
		}
		// Login codes come first. Then the groups of the user win.
		if i > 0 {
			continue
		}
		for _, name := range p.own() {
			if p.takes(name, msg) && hits(p[name].Also, msg) {
				return name
			}
		}
	}
	return ""
}

// look finds the kinds that a mail looks like. This is slow, so it does it only when needed.
type look struct {
	msg    *Msg
	kinds  int
	isDone bool
}

func (l *look) like(kind int) bool {
	if !l.isDone {
		l.kinds, l.isDone = looksLike(l.msg.Sender()+"\n"+l.msg.Subject), true
	}
	return l.kinds>>kind&1 == 1
}

// takes is false if the group is off, or if the user took this sender out of it.
func (p Policy) takes(name string, msg *Msg) bool { return !p[name].Off && !hits(p[name].Except, msg) }

// Person reports whether the People rule keeps this mail.
func (p Policy) Person(msg *Msg, robot bool) bool {
	builtin := p[NamePeople]
	switch {
	case builtin.Off || hits(builtin.Except, msg):
		return false
	case hits(builtin.Also, msg):
		return true
	}
	return !robot && !Automated(msg)
}

// KeepStarred reports whether starred mail stays in the inbox.
func (p Policy) KeepStarred() bool { return !p[NameStarred].Off }
