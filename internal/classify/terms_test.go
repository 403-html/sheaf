package classify

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Each shown term must really match its rule.
func TestTermsMatch(t *testing.T) {
	check := func(name string, re *regexp.Regexp, terms []string) {
		if re == nil {
			if len(terms) > 0 {
				t.Error(name, terms)
			}
			return
		}
		if len(terms) < 3 {
			t.Error(name, "too few terms", terms)
		}
		for _, s := range terms {
			x := strings.NewReplacer("#", "12345", "…", "x").Replace(s)
			if !slices.ContainsFunc([]string{x, x + ".", x + ".com"}, re.MatchString) {
				t.Errorf("%s: %q does not match", name, s)
			}
		}
	}
	all := AllTerms()
	for _, r := range protected {
		check(r.reason+" subject", r.subject, all[r.reason].Subject)
		check(r.reason+" domain", r.domain, all[r.reason].Domains)
		check(r.reason+" name", r.local, all[r.reason].Names)
	}
	check("People", robotLocal, all["People"].Names)
	for _, w := range []string{"password", "# … code", "nowe logowanie"} {
		if !slices.Contains(all["Security"].Subject, w) {
			t.Error("missing", w, all["Security"].Subject)
		}
	}
}
