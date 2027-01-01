package pattern

import (
	"strings"
	"testing"
)

func TestTyped(t *testing.T) {
	old := strings.Fields("* replied to post in r/polska")
	for text, want := range map[string]string{
		"* replied to post in r/polska": "* replied to post in r/polska", // no change
		"  Order 1234, SHIPPED! ":       "order * shipped",
		"report ? **":                   "report ? **",
		"* 12 done":                     "* done",
		"":                              "",
	} {
		if got := strings.Join(Typed(text, old), " "); got != want {
			t.Errorf("%q: %q, not %q", text, got, want)
		}
	}
}
