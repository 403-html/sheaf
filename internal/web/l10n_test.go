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
	data, err := os.ReadFile("static/l10n/" + lang + ".ftl")
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for _, entries := range entry.FindAllStringSubmatch(string(data), -1) {
		if _, dup := values[entries[1]]; dup {
			t.Error(lang, "has two texts for", entries[1])
		}
		values[entries[1]] = entries[2]
	}
	return values
}

// Each language has the same texts, with the same variables.
func TestLanguagesMatch(t *testing.T) {
	english := texts(t, "en")
	vars := func(text string) []string {
		values := usedIn.FindAllString(text, -1)
		slices.Sort(values)
		return slices.Compact(values)
	}
	files, _ := filepath.Glob("static/l10n/*.ftl")
	for _, folder := range files {
		lang := strings.TrimSuffix(filepath.Base(folder), ".ftl")
		other := texts(t, lang)
		for id, text := range english {
			if old, ok := other[id]; !ok || !slices.Equal(vars(text), vars(old)) {
				t.Errorf("%s: %s is missing or has other variables", lang, id)
			}
		}
		if len(other) != len(english) {
			t.Error(lang, "has", len(other), "texts, en has", len(english))
		}
	}
	// The page uses only texts that exist.
	for _, folder := range pageFiles(t) {
		data, _ := os.ReadFile(folder)
		for _, match := range regexp.MustCompile(`\btr\("([\w-]+)"[,)]`).FindAllStringSubmatch(string(data), -1) {
			if _, ok := english[match[1]]; !ok {
				t.Error(folder, "uses an unknown text:", match[1])
			}
		}
	}
}

// Each message that the Go code sends to the page has a translation.
func TestServerTextsKnown(t *testing.T) {
	known := map[string]bool{}
	for id, text := range texts(t, "en") {
		if strings.HasPrefix(id, "srv-") {
			known[place.ReplaceAllString(text, "•")] = true
		}
	}
	find := regexp.MustCompile(`(?:errors\.New|fmt\.Errorf|\.Say|append\((?:why|r\.Reasons),|note =) ?\(?((?:"[^"]*"(?:, )?)+) ?(\+)?`)
	quoted := regexp.MustCompile(`"([^"]*)"`)
	internal := []string{"this server does not report new mail", "redirect refused", "https only", "status •", "•",
		"• is already allowed, as •", "person •: scan: •", "cannot delete the folder of person •: •", "the key file • is missing. Put it back from your backup", "the key file • is damaged"} // never on the page alone
	count := 0
	for _, dir := range []string{"app", "core", "groups", "moves", "rules", "compose", "search", "shelves", "sites", "news", "discover", "classify", "mailbox", "markup", "pattern"} {
		files, _ := filepath.Glob("../" + dir + "/*.go")
		if len(files) == 0 {
			t.Error("no code in", dir)
		}
		for _, folder := range files {
			if strings.HasSuffix(folder, "_test.go") {
				continue
			}
			data, _ := os.ReadFile(folder)
			for _, match := range find.FindAllStringSubmatch(string(data), -1) {
				for _, quote := range quoted.FindAllStringSubmatch(match[1], -1) {
					count++
					text := strings.TrimPrefix(place.ReplaceAllString(quote[1], "•"), "•: ")
					ok := known[text] || slices.Contains(internal, text) || text == "• • of • mails" || text == ""
					for key := range known {
						ok = ok || match[2] == "+" && strings.HasPrefix(key, text+"•")
					}
					if !ok {
						t.Errorf("%s: no translation for %q", folder, quote[1])
					}
				}
			}
		}
	}
	if count < 80 {
		t.Error("the search found only", count, "messages")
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
