package web

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	entry  = regexp.MustCompile(`(?m)^([a-zA-Z][\w-]*) = (.*(?:\n[ }].*)*)`)
	usedIn = regexp.MustCompile(`\$[a-z]+`)
	place  = regexp.MustCompile(`\{[^{}]*\}|%[a-z]`)
)

func texts(t *testing.T, lang string) map[string]string {
	b, err := os.ReadFile("static/l10n/" + lang + ".ftl")
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	for _, e := range entry.FindAllStringSubmatch(string(b), -1) {
		if _, dup := m[e[1]]; dup {
			t.Error(lang, "has two texts for", e[1])
		}
		m[e[1]] = e[2]
	}
	return m
}

// Each language has the same texts, with the same variables.
func TestLanguagesMatch(t *testing.T) {
	en := texts(t, "en")
	vars := func(s string) []string {
		v := usedIn.FindAllString(s, -1)
		slices.Sort(v)
		return slices.Compact(v)
	}
	files, _ := filepath.Glob("static/l10n/*.ftl")
	for _, f := range files {
		lang := strings.TrimSuffix(filepath.Base(f), ".ftl")
		other := texts(t, lang)
		for id, s := range en {
			if o, ok := other[id]; !ok || !slices.Equal(vars(s), vars(o)) {
				t.Errorf("%s: %s is missing or has other variables", lang, id)
			}
		}
		if len(other) != len(en) {
			t.Error(lang, "has", len(other), "texts, en has", len(en))
		}
	}
	// The page uses only texts that exist.
	for _, f := range pageFiles(t) {
		b, _ := os.ReadFile(f)
		for _, m := range regexp.MustCompile(`\btr\("([\w-]+)"[,)]`).FindAllStringSubmatch(string(b), -1) {
			if _, ok := en[m[1]]; !ok {
				t.Error(f, "uses an unknown text:", m[1])
			}
		}
	}
}

// Each message that the Go code sends to the page has a translation.
func TestServerTextsKnown(t *testing.T) {
	known := map[string]bool{}
	for id, s := range texts(t, "en") {
		if strings.HasPrefix(id, "srv-") {
			known[place.ReplaceAllString(s, "•")] = true
		}
	}
	find := regexp.MustCompile(`(?:errors\.New|fmt\.Errorf|a\.say|append\((?:why|r\.Reasons),|note =) ?\(?((?:"[^"]*"(?:, )?)+) ?(\+)?`)
	quoted := regexp.MustCompile(`"([^"]*)"`)
	internal := []string{"this server does not report new mail", "redirect refused", "https only", "status •", "•",
		"• is already allowed, as •", "person •: scan: •", "cannot delete the folder of person •: •", "the key file • is missing. Put it back from your backup", "the key file • is damaged"} // never on the page alone
	n := 0
	for _, dir := range []string{"app", "classify", "mailbox", "pattern", "people"} {
		files, _ := filepath.Glob("../" + dir + "/*.go")
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, _ := os.ReadFile(f)
			for _, m := range find.FindAllStringSubmatch(string(b), -1) {
				for _, q := range quoted.FindAllStringSubmatch(m[1], -1) {
					n++
					s := strings.TrimPrefix(place.ReplaceAllString(q[1], "•"), "•: ")
					ok := known[s] || slices.Contains(internal, s) || s == "• • of • mails" || s == ""
					for k := range known {
						ok = ok || m[2] == "+" && strings.HasPrefix(k, s+"•")
					}
					if !ok {
						t.Errorf("%s: no translation for %q", f, q[1])
					}
				}
			}
		}
	}
	if n < 80 {
		t.Error("the search found only", n, "messages")
	}
}

// pageFiles lists the code of the page, without the Fluent library.
func pageFiles(t *testing.T) []string {
	t.Helper()
	top, _ := filepath.Glob("static/*.js")
	parts, _ := filepath.Glob("static/*/*.js")
	files := slices.DeleteFunc(append(top, parts...), func(name string) bool {
		return strings.HasPrefix(filepath.ToSlash(name), "static/fluent/")
	})
	if len(files) < 2 {
		t.Fatal("found no page code")
	}
	return files
}
