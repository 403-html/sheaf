package classify

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Each shown term must really match its rule.
func TestTermsMatch(t *testing.T) {
	check := func(name string, expr *regexp.Regexp, terms []string) {
		if expr == nil {
			if len(terms) > 0 {
				t.Error(name, terms)
			}
			return
		}
		if len(terms) < 3 {
			t.Error(name, "too few terms", terms)
		}
		for _, text := range terms {
			one := strings.NewReplacer("#", "12345", "…", "x").Replace(text)
			if !slices.ContainsFunc([]string{one, one + ".", one + ".com"}, expr.MatchString) {
				t.Errorf("%s: %q does not match", name, text)
			}
		}
	}
	all := AllTerms()
	for _, rule := range protected {
		check(rule.reason+" subject", rule.subject, all[rule.reason].Subject)
		check(rule.reason+" domain", rule.domain, all[rule.reason].Domains)
		check(rule.reason+" name", rule.local, all[rule.reason].Names)
	}
	check("People", robotLocal, all["People"].Names)
	for _, word := range []string{"password", "# … code", "nowe logowanie"} {
		if !slices.Contains(all["Security"].Subject, word) {
			t.Error("missing", word, all["Security"].Subject)
		}
	}
}
