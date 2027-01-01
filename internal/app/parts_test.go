package app

import (
	"testing"

	"github.com/403-html/sheaf/internal/classify"
)

// Each account has its own latest mail, examples and folder.
func TestRowParts(t *testing.T) {
	row := &Row{Counts: map[int64]int{}, Unread: map[int64]int{}, Starred: map[int64]int{}}
	for _, msg := range []*classify.Msg{{Account: 1, Subject: "old", Date: 5, Folder: "Shop"}, {Account: 2, Subject: "new", Date: 9}, {Account: 1, Subject: "older", Date: 3, Folder: "Shop"}} {
		row.add(msg)
	}
	part, onePart := row.Parts[1], row.Parts[2]
	if row.Last != "new" || row.Latest != 9 || row.Folder != "" || len(row.Examples) != 3 {
		t.Error(row.Part)
	}
	if part.Last != "old" || part.Latest != 5 || part.Folder != "Shop" || len(part.Examples) != 2 || onePart.Last != "new" || onePart.Latest != 9 || onePart.Folder != "" {
		t.Error(part, onePart)
	}
}
