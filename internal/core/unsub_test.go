package core

import (
	"testing"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/groups"
)

func TestUnsubMethod(t *testing.T) {
	for _, test := range []struct {
		h      string
		post   bool
		group  int
		pass   bool
		method string
		risky  bool
	}{
		{"<mailto:a@b.c>, <https://b.c/x>", true, groups.Patterned, false, "post", false},
		{"<mailto:a@b.c>, <https://b.c/x>", false, groups.Patterned, false, "mail", false},
		{"<http://b.c/x>", true, groups.Patterned, false, "link", false},
		{"<https://b.c/x>", true, groups.Spam, false, "post", true},
		{"<https://b.c/x>", true, groups.Spam, true, "post", false},
		{"<javascript:alert(1)>", true, groups.Patterned, false, "", false},
		{"<https://b.c/x>", true, groups.Suspicious, true, "", false},
	} {
		unsub := UnsubOf(&classify.Msg{Unsub: test.h, UnsubPost: test.post, AuthPass: test.pass}, test.group)
		if unsub == nil && test.method != "" || unsub != nil && (unsub.Method != test.method || unsub.Risky != test.risky) {
			t.Errorf("%+v: %+v", test, unsub)
		}
	}
}
