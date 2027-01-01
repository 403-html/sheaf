package pattern

import (
	"cmp"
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
		cluster := bestGap(subjects, left)
		if cluster == nil {
			break
		}
		out = append(out, *cluster)
		left = slices.DeleteFunc(left, func(i int) bool { return slices.Contains(cluster.Members, i) })
	}
	return out
}

// bestGap takes the words in a row that most subjects share, and the longest of these.
func bestGap(subjects [][]string, left []int) *Cluster {
	runs := map[string][]int{}
	for _, i := range left {
		for _, key := range wordRuns(subjects[i]) {
			if last := len(runs[key]) - 1; last < 0 || runs[key][last] != i {
				runs[key] = append(runs[key], i)
			}
		}
	}
	var best *Cluster
	for key, members := range runs {
		if len(members) < MinMessages || best != nil && len(members) < len(best.Members) {
			continue
		}
		if cluster := gapAround(strings.Fields(key), subjects, members); cluster != nil && (best == nil || cluster.beats(best)) {
			best = cluster
		}
	}
	return best
}

// wordRuns are all words in a row near the start of a subject that are fixed enough.
func wordRuns(words []string) (out []string) {
	for start := range min(len(words), gapLead+1) {
		for end := start + gapFixed; end <= min(len(words), start+gapRun); end++ {
			if Fixed(words[start:end]) >= gapFixed {
				out = append(out, strings.Join(words[start:end], " "))
			}
		}
	}
	return out
}

func (c *Cluster) beats(other *Cluster) bool {
	return cmp.Or(
		cmp.Compare(len(c.Members), len(other.Members)),
		cmp.Compare(Fixed(c.Template), Fixed(other.Template)),
		cmp.Compare(len(c.Template), len(other.Template)),
		cmp.Compare(strings.Join(other.Template, " "), strings.Join(c.Template, " ")),
	) > 0
}

// gapAround puts "**" before and after the run, only where the subjects need it, and
// keeps the words that all of them have at the end.
func gapAround(run []string, subjects [][]string, members []int) *Cluster {
	before, after := false, false
	for _, i := range members {
		words := subjects[i]
		start := strings.Index(" "+strings.Join(words, " ")+" ", " "+strings.Join(run, " ")+" ")
		before = before || start > 0
		after = after || len(words) > len(run) && !(start > 0 && slices.Equal(words[len(words)-len(run):], run))
	}
	tpl := slices.Clone(run)
	if before {
		tpl = append([]string{Rest}, tpl...)
	}
	if after {
		tpl = append(append(tpl, Rest), ending(subjects, members, len(run))...)
	}
	cluster := &Cluster{Template: tpl}
	texts := map[string]bool{}
	for _, i := range members {
		if Match(tpl, subjects[i]) {
			cluster.Members = append(cluster.Members, i)
			texts[strings.Join(subjects[i], " ")] = true
		}
	}
	if len(cluster.Members) < MinMessages || len(texts) < 2 {
		return nil
	}
	return cluster
}

// ending returns the words that all subjects share at the end, after the run.
func ending(subjects [][]string, members []int, run int) []string {
	first := subjects[members[0]]
	size := len(first) - run
	for _, i := range members {
		words, same := subjects[i], 0
		for same < min(size, len(words)-run) && words[len(words)-1-same] == first[len(first)-1-same] {
			same++
		}
		size = same
	}
	return slices.Clone(first[len(first)-size:])
}
