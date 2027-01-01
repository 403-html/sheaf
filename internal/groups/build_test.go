package groups

import (
	"fmt"
	"testing"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/store"
)

func mailsFrom(sender string, subjects ...string) (msgs []*classify.Msg) {
	for i, subject := range subjects {
		msgs = append(msgs, &classify.Msg{ID: int64(i + 1), Account: 1, Kind: "work", FromAddr: sender, FromName: "Shop", Subject: subject, ListUnsub: true})
	}
	return msgs
}

// The pattern with more fixed words wins, also if the user made it later.
func TestNarrowRuleWins(t *testing.T) {
	policy := classify.Policy{"own1": {Title: "Parcels"}, "own2": {Title: "Returns"}}
	rules := []store.Rule{
		{ID: 1, Sender: "no-reply@shop.example", Pattern: "order **", Action: ToGroup + "own1"},
		{ID: 2, Sender: "no-reply@shop.example", Pattern: "order return label **", Action: ToGroup + "own2"},
	}
	rows := Build(mailsFrom("no-reply@shop.example", "Order sent today", "Order return label 5"), rules, nil, nil, policy)
	got := map[string]string{}
	for _, row := range rows {
		for _, msg := range row.Msgs {
			got[msg.Subject] = row.Reasons[0]
		}
	}
	if got["Order sent today"] != "own1" || got["Order return label 5"] != "own2" {
		t.Error(got)
	}
}

// A changing part can have any length, and the mails still make one pattern.
func TestPatternWithGap(t *testing.T) {
	var subjects []string
	for i, item := range []string{"Lamp", "Red kitchen chair", "Very long garden table set", "Cup and plate", "Old wooden box for tea"} {
		subjects = append(subjects, fmt.Sprintf("Your parcel with %s is on the way %d", item, i))
	}
	mails := mailsFrom("no-reply@post.example", append(subjects, "Terms of use")...)
	for _, msg := range mails {
		msg.ListUnsub = false // a newsletter makes one row for all
	}
	rows := Build(mails, nil, nil, nil, classify.Policy{})
	sizes := map[int]int{}
	for _, row := range rows {
		sizes[row.Group] += len(row.Msgs)
	}
	if sizes[Patterned] != len(subjects) || sizes[Single] != 1 {
		for _, row := range rows {
			t.Errorf("%d %q %d", row.Group, row.Pattern, len(row.Msgs))
		}
	}
}

// A sender that becomes automated leaves the list of people.
func TestMachine(t *testing.T) {
	old := classify.Policy{classify.NamePeople: {Also: []string{"bot@shop.example", "anna@shop.example"}}}
	policy, marks := Machine("bot@shop.example", mailsFrom("bot@shop.example", "Hello"), old)
	if also := policy[classify.NamePeople].Also; len(also) != 1 || also[0] != "anna@shop.example" || len(marks) != 0 {
		t.Error(also, marks)
	}
	if len(old[classify.NamePeople].Also) != 2 {
		t.Error("the old policy changed")
	}
}
