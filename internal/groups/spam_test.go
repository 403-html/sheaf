package groups

import (
	"testing"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/store"
)

// Spam that the user decided about gets its own row. New spam stays in sight.
func TestOurSpam(t *testing.T) {
	mail := func(id int64, acct int64, from, mid, subject string) *classify.Msg {
		return &classify.Msg{ID: id, Account: acct, Kind: "private", FromAddr: from, MessageID: mid, Subject: subject}
	}
	spam := []*classify.Msg{
		mail(1, 1, "a@ruled.example", "m1", "Sale 1"), mail(2, 2, "a@ruled.example", "m2", "Sale 2"),
		mail(3, 1, "b@moved.example", "m3", "Hello"), mail(4, 1, "b@moved.example", "m4", "Hello again"),
		mail(5, 2, "c@other.example", "m3", "The same id in another account"), mail(6, 1, "d@none.example", "", "No id"),
	}
	rules := []store.Rule{{ID: 1, Account: 1, Sender: "a@ruled.example", Pattern: "**", Action: "spam"}, {ID: 2, Sender: "d@none.example", Pattern: "**", Action: "archive"}}
	ours := OurSpam(rules, map[string]bool{store.MailKey(1, "m3"): true})
	got := map[string]int{}
	for _, row := range SpamRows(spam, spam, ours, nil, nil) {
		if row.Ours && row.Good {
			t.Error("the user already decided about", row.Key)
		}
		if row.Ours {
			got[row.Sender] += len(row.Msgs)
		}
	}
	if len(got) != 2 || got["a@ruled.example"] != 1 || got["b@moved.example"] != 1 {
		t.Error("ours:", got)
	}
}
