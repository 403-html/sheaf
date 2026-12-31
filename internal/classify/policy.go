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
var Builtins = []string{"People", "Security", "HR", "Bank", "Health", "Government", "School", "Suspicious", "Starred"}

// Own groups of the user have the names own1, own2 and so on.
var ownName = regexp.MustCompile(`^own\d{1,6}$`)

func IsOwn(name string) bool { return ownName.MatchString(name) }

// Named reports whether the user can change the name and the icon.
func Named(name string) bool {
	return IsOwn(name) || slices.ContainsFunc(protected, func(r rule) bool { return r.reason == name })
}

func (p Policy) own() []string {
	var out []string
	for name := range p {
		if IsOwn(name) {
			out = append(out, name)
		}
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b)) })
	return out
}

// Names lists all rules in the order of the page. Own groups follow the built-in ones.
func (p Policy) Names() []string {
	return slices.Insert(slices.Clone(Builtins), slices.Index(Builtins, "Suspicious"), p.own()...)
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
	if name == "Suspicious" && b.Off {
		return errors.New("Suspicious can not be off")
	}
	for _, list := range []*[]string{&b.Also, &b.Except} {
		out := []string{}
		for _, e := range *list {
			e = strings.TrimPrefix(fold(e), "@")
			if e == "" || slices.Contains(out, e) {
				continue
			}
			if name == "Starred" {
				return errors.New("Starred has no list")
			}
			if (name == "People" || name == "Suspicious") && !senderEntry.MatchString(e) {
				return errors.New("Enter an address or a domain")
			}
			if utf8.RuneCountInString(e) < 3 || len(e) > 200 {
				return errors.New("Use at least 3 characters")
			}
			out = append(out, e)
		}
		*list = out
	}
	return nil
}

var isSender = memo.Of(senderEntry.MatchString)

// hits reports whether an entry matches the sender or the subject.
func hits(list []string, m *Msg) bool {
	if len(list) == 0 {
		return false
	}
	real := m.Hidden()
	return hitsAs(list, m, m.FromAddr) || real != "" && hitsAs(list, m, real)
}

func hitsAs(list []string, m *Msg, addr string) bool {
	addr = strings.ToLower(addr)
	host := addr[strings.LastIndex(addr, "@")+1:]
	subj := pattern.Clean(m.Subject)
	for _, e := range list {
		switch {
		case !isSender(e):
			if hasWord(subj, e) {
				return true
			}
		case strings.Contains(e, "@"):
			if addr == e {
				return true
			}
		case host == e || strings.HasSuffix(host, "."+e):
			return true
		}
	}
	return false
}

// hasWord finds a word start, so "bank" does not match "databank".
func hasWord(s, w string) bool {
	for from := 0; ; {
		i := strings.Index(s[from:], w)
		if i < 0 {
			return false
		}
		r, _ := utf8.DecodeLastRuneInString(s[:from+i])
		if from+i == 0 || !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return true
		}
		from += i + len(w)
	}
}

// Protected returns the protected group of a mail, or "". Only the user fills
// a group, unless Auto is on.
func (p Policy) Protected(m *Msg) string { return p.find(m, false) }

// Locked returns why a rule must not move a mail, or "". Mail that only looks
// like a protected kind is also locked.
func (p Policy) Locked(m *Msg) string { return p.find(m, true) }

func (p Policy) find(m *Msg, guess bool) string {
	if b, ok := p[m.Group]; ok && Named(m.Group) && !b.Off && !hits(b.Except, m) {
		return m.Group
	}
	looks := -1 // the kinds that this mail looks like, found only when needed
	match := func(i int) bool {
		if looks < 0 {
			looks = looksLike(m.Sender() + "\n" + m.Subject)
		}
		return looks>>i&1 == 1
	}
	for i, r := range protected {
		b := p[r.reason]
		if !b.Off && !hits(b.Except, m) && (hits(b.Also, m) || (guess || b.Auto) && match(i)) {
			return r.reason
		}
		// Login codes come first. Then the groups of the user win.
		if i == 0 {
			for _, name := range p.own() {
				if b := p[name]; !b.Off && !hits(b.Except, m) && hits(b.Also, m) {
					return name
				}
			}
		}
	}
	return ""
}

// Person reports whether the People rule keeps this mail.
func (p Policy) Person(m *Msg, robot bool) bool {
	b := p["People"]
	switch {
	case b.Off || hits(b.Except, m):
		return false
	case hits(b.Also, m):
		return true
	}
	return !robot && !Automated(m)
}

// KeepStarred reports whether starred mail stays in the inbox.
func (p Policy) KeepStarred() bool { return !p["Starred"].Off }
