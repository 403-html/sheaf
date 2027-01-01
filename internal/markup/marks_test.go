package markup

import (
	"strings"
	"testing"
)

func TestMarksWithoutEnd(t *testing.T) {
	for text, want := range map[string]string{
		"*a **b":    "",
		"*a*b c*":   "<p><em>a*b c</em></p>",
		"**a***":    "<p><strong>a*</strong></p>",
		"*a**b**c*": "<p><em>a<strong>b</strong>c</em></p>",
	} {
		if got, used := Rich(text); used != (want != "") || used && strings.TrimSpace(got) != want {
			t.Errorf("%q: %s", text, got)
		}
	}
}
