package classify

import (
	"maps"
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
	"sync"
	"unicode"
)

// Terms shows what a built-in rule looks for. "#" is a number, "…" is any text.
type Terms struct {
	Subject []string `json:"subject"`
	Domains []string `json:"domains"`
	Names   []string `json:"names"` // the part before the @
}

// AllTerms reads the lists from the rules themselves, so both always agree.
var AllTerms = sync.OnceValue(func() map[string]Terms {
	out := map[string]Terms{
		"People":     {Names: list(robotLocal)},
		"Suspicious": {Domains: slices.Sorted(maps.Keys(brands))},
	}
	for _, r := range protected {
		out[r.reason] = Terms{list(r.subject), list(r.domain), list(r.local)}
	}
	return out
})

func list(re *regexp.Regexp) []string {
	if re == nil {
		return nil
	}
	tree, err := syntax.Parse(re.String(), syntax.Perl)
	if err != nil {
		return nil
	}
	out := []string{}
	for _, s := range texts(tree) {
		if s = strings.Trim(strings.Join(strings.Fields(s), " "), ". "); s != "" {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// texts lists the texts that an expression finds, with every optional part.
func texts(re *syntax.Regexp) []string {
	switch re.Op {
	case syntax.OpLiteral:
		return []string{string(re.Rune)}
	case syntax.OpCharClass:
		return class(re.Rune)
	case syntax.OpCapture, syntax.OpQuest, syntax.OpPlus, syntax.OpRepeat:
		return texts(re.Sub[0])
	case syntax.OpStar:
		if re.Sub[0].Op == syntax.OpAnyCharNotNL {
			return []string{" … "}
		}
	case syntax.OpAlternate:
		var out []string
		for _, s := range re.Sub {
			out = append(out, texts(s)...)
		}
		return out
	case syntax.OpConcat:
		out := []string{""}
		for _, s := range re.Sub {
			var next []string
			for _, a := range out {
				for _, b := range texts(s) {
					next = append(next, a+b)
				}
			}
			out = next
		}
		return out
	}
	return []string{""}
}

func class(pairs []rune) []string {
	if len(pairs) > 0 && pairs[0] == 0 { // all but some signs
		return []string{" … "}
	}
	if len(pairs) == 2 && pairs[0] == '0' && pairs[1] == '9' {
		return []string{"#"}
	}
	var out []string
	for i := 0; i < len(pairs); i += 2 {
		for r := pairs[i]; r <= pairs[i+1] && len(out) < 8; r++ {
			if unicode.IsLetter(r) {
				out = append(out, string(r))
			}
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}
