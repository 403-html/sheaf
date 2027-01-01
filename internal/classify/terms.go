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
		NamePeople:     {Names: list(robotLocal)},
		NameSuspicious: {Domains: slices.Sorted(maps.Keys(brands))},
	}
	for _, rule := range protected {
		out[rule.reason] = Terms{list(rule.subject), list(rule.domain), list(rule.local)}
	}
	return out
})

func list(expr *regexp.Regexp) []string {
	if expr == nil {
		return nil
	}
	tree, err := syntax.Parse(expr.String(), syntax.Perl)
	if err != nil { // uncovered: the expression was compiled before
		return nil
	}
	out := []string{}
	for _, text := range texts(tree) {
		if text = strings.Trim(strings.Join(strings.Fields(text), " "), ". "); text != "" {
			out = append(out, text)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// texts lists the texts that an expression finds, with every optional part.
func texts(expr *syntax.Regexp) []string {
	switch expr.Op {
	case syntax.OpLiteral:
		return []string{string(expr.Rune)}
	case syntax.OpCharClass:
		return class(expr.Rune)
	case syntax.OpCapture, syntax.OpQuest, syntax.OpPlus, syntax.OpRepeat:
		return texts(expr.Sub[0])
	case syntax.OpStar:
		if expr.Sub[0].Op == syntax.OpAnyCharNotNL {
			return []string{" … "}
		}
	case syntax.OpAlternate:
		var out []string
		for _, part := range expr.Sub {
			out = append(out, texts(part)...)
		}
		return out
	case syntax.OpConcat:
		out := []string{""}
		for _, part := range expr.Sub {
			var next []string
			for _, start := range out {
				for _, end := range texts(part) {
					next = append(next, start+end)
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
		for char := pairs[i]; char <= pairs[i+1] && len(out) < 8; char++ {
			if unicode.IsLetter(char) {
				out = append(out, string(char))
			}
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}
