package pattern

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestGaps(t *testing.T) {
	for _, test := range []struct {
		in   string // subjects, separated by "|"
		want string
	}{
		{"How was your order from Ramen Shop?|How was your order from Bell's?|How was your order from Tasty Kebab Main Street?", "how was your order from **"},
		{"Anna mentioned you in Golf Club|Big Bob mentioned you in News|Cid mentioned you in My Very Long Club", "** mentioned you in **"},
		{"Your flight to Rome is coming up soon|Your flight to New York is coming up soon|Your flight to Rio de Janeiro is coming up soon", "your flight to ** is coming up soon"},
		{"How was your order from A failed test?|How was your order from Bell's?|How was your order from Tasty Kebab?", ""},   // a signal word stays in sight
		{"Your plan for Realms has started|We renewed the old plan for Realms|Thank you so much for the plan for Realms", ""}, // different sentences
		{"Hello big world|Hello old friend of mine|Hello you", ""},
		{"Track your order now|Track your order now please|Rate us", ""}, // only two
	} {
		var toks [][]string
		for _, text := range strings.Split(test.in, "|") {
			toks = append(toks, Parse(text))
		}
		got := ""
		if clusters := Gaps(toks); len(clusters) > 0 {
			got = strings.Join(clusters[0].Template, " ")
			for _, i := range clusters[0].Members {
				if !Match(clusters[0].Template, toks[i]) {
					t.Error(got, toks[i])
				}
			}
		}
		if got != test.want {
			t.Errorf("%q: %q, not %q", test.in, got, test.want)
		}
	}
}

func TestGapMatch(t *testing.T) {
	for _, test := range []struct {
		pat, subject string
		want         bool
	}{
		{"your flight to ** is coming", "Your flight to New York is coming", true},
		{"your flight to ** is coming", "Your flight to New York is late", false},
		{"your flight to ** is coming", "Your flight to New York is cancelled is coming", false},
		{"** mentioned you in **", "Bob mentioned you in News", true},
		{"** sent you *", "Anna Nowak sent you 5 photos", false},
		{"weekly news **", "Weekly news", true},
	} {
		if got := Match(strings.Fields(test.pat), Parse(test.subject)); got != test.want {
			t.Errorf("%q %q: %v", test.pat, test.subject, got)
		}
	}
	holes := Holes(strings.Fields("** paid * to ** today"), []string{"Anna Nowak paid 50 to Big Shop Ltd today"})
	if len(holes) != 3 || holes[0].Examples[0] != "anna nowak" || holes[1].Examples[0] != "50" || holes[2].Examples[0] != "big shop ltd" {
		t.Error(holes)
	}
	for text, ok := range map[string]bool{"your ** is ready": true, "** a word ** b ** c": true, "** a1 word ** b ** c ** d": false, "word ** **": false, "**": true} {
		if (Valid(strings.Fields(text)) == nil) != ok {
			t.Error(text)
		}
	}
	for _, test := range []struct {
		broad, narrow string
		want          bool
	}{
		{"order from ** is ready", "order from ? is ready", true}, {"order from ** is ready", "order from ** is ready", false},
		{"order from ? is ready", "order from ** is ready", false}, {"order **", "order from ** is ready", true}, {"order from **", "order for web", false},
	} {
		if got := Covers(strings.Fields(test.broad), strings.Fields(test.narrow)); got != test.want {
			t.Errorf("%q covers %q: %v", test.broad, test.narrow, got)
		}
	}
}

func TestGapsAreFast(t *testing.T) {
	var toks [][]string
	for i := range 1500 {
		toks = append(toks, strings.Fields(fmt.Sprintf("w%d alpha beta gamma x%d y%d z%d delta epsilon q%d r%d s%d", i, i%7, i%50, i, i%3, i%11, i)))
	}
	now := time.Now()
	Gaps(toks)
	if wait := time.Since(now); wait > 3*time.Second {
		t.Error(wait)
	}
}
