package app

import (
	"testing"

	"github.com/403-html/sheaf/internal/classify"
)

// Each account has its own latest mail, examples and folder.
func TestRowParts(t *testing.T) {
	r := &Row{Counts: map[int64]int{}, Unread: map[int64]int{}, Starred: map[int64]int{}}
	for _, m := range []*classify.Msg{{Account: 1, Subject: "old", Date: 5, Folder: "Shop"}, {Account: 2, Subject: "new", Date: 9}, {Account: 1, Subject: "older", Date: 3, Folder: "Shop"}} {
		r.add(m)
	}
	a, b := r.Parts[1], r.Parts[2]
	if r.Last != "new" || r.Latest != 9 || r.Folder != "" || len(r.Examples) != 3 {
		t.Error(r.Part)
	}
	if a.Last != "old" || a.Latest != 5 || a.Folder != "Shop" || len(a.Examples) != 2 || b.Last != "new" || b.Latest != 9 || b.Folder != "" {
		t.Error(a, b)
	}
}
