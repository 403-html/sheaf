package pattern

import (
	"slices"
	"strings"
)

const (
	gapFixed = 3  // words that identify a pattern with any text
	gapRun   = 12 // the longest run of words that Gaps looks for
	gapLead  = 2  // more words before the run are a different sentence, not a name
)

// Gaps finds patterns with a changing part of any length, such as "how was your order
// from **". It is for subjects that fit no other pattern. The result is deterministic.
func Gaps(subjects [][]string) []Cluster {
	var out []Cluster
	left := make([]int, len(subjects))
	for i := range left {
		left[i] = i
	}
	for len(left) >= MinMessages {
		c := bestGap(subjects, left)
		if c == nil {
			break
		}
		out = append(out, *c)
		left = slices.DeleteFunc(left, func(i int) bool { return slices.Contains(c.Members, i) })
	}
	return out
}

// bestGap takes the words in a row that most subjects share, and the longest of these.
func bestGap(subjects [][]string, left []int) *Cluster {
	runs := map[string][]int{}
	for _, i := range left {
		t := subjects[i]
		for a := range min(len(t), gapLead+1) {
			for z := a + gapFixed; z <= min(len(t), a+gapRun); z++ {
				if k := strings.Join(t[a:z], " "); Fixed(t[a:z]) >= gapFixed && (len(runs[k]) == 0 || runs[k][len(runs[k])-1] != i) {
					runs[k] = append(runs[k], i)
				}
			}
		}
	}
	var best *Cluster
	better := func(a, b *Cluster) bool {
		x, y := strings.Join(a.Template, " "), strings.Join(b.Template, " ")
		switch {
		case len(a.Members) != len(b.Members):
			return len(a.Members) > len(b.Members)
		case Fixed(a.Template) != Fixed(b.Template):
			return Fixed(a.Template) > Fixed(b.Template)
		case len(a.Template) != len(b.Template):
			return len(a.Template) > len(b.Template)
		}
		return x < y
	}
	for k, in := range runs {
		if len(in) < MinMessages || best != nil && len(in) < len(best.Members) {
			continue
		}
		if c := gapAround(strings.Fields(k), subjects, in); c != nil && (best == nil || better(c, best)) {
			best = c
		}
	}
	return best
}

// gapAround puts "**" before and after the run, only where the subjects need it, and
// keeps the words that all of them have at the end.
func gapAround(run []string, subjects [][]string, in []int) *Cluster {
	before, after := false, false
	for _, i := range in {
		t := subjects[i]
		at := strings.Index(" "+strings.Join(t, " ")+" ", " "+strings.Join(run, " ")+" ")
		before = before || at > 0
		after = after || len(t) > len(run) && !(at > 0 && slices.Equal(t[len(t)-len(run):], run))
	}
	tpl := slices.Clone(run)
	if before {
		tpl = append([]string{Rest}, tpl...)
	}
	if after {
		tpl = append(append(tpl, Rest), ending(subjects, in, len(run))...)
	}
	c := &Cluster{Template: tpl}
	texts := map[string]bool{}
	for _, i := range in {
		if Match(tpl, subjects[i]) {
			c.Members = append(c.Members, i)
			texts[strings.Join(subjects[i], " ")] = true
		}
	}
	if len(c.Members) < MinMessages || len(texts) < 2 {
		return nil
	}
	return c
}

// ending returns the words that all subjects share at the end, after the run.
func ending(subjects [][]string, in []int, run int) []string {
	first := subjects[in[0]]
	n := len(first) - run
	for _, i := range in {
		t, k := subjects[i], 0
		for k < min(n, len(t)-run) && t[len(t)-1-k] == first[len(first)-1-k] {
			k++
		}
		n = k
	}
	return slices.Clone(first[len(first)-n:])
}
