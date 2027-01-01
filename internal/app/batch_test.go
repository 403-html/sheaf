package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/rules"
	"github.com/403-html/sheaf/internal/search"
)

func TestBatch(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	for _, folder := range []string{"Archive", "Firm"} {
		if err := env.srv.AddFolder("work", folder); err != nil {
			t.Fatal(err)
		}
	}
	env.send("work", bot, "Report number %d is ready", 4)
	env.send("work", "Shop <news@shop.example>", "Offer %d of the week for you", 4)
	env.send("work", "Ann <ann@firm.example>", "Lunch", 1)
	env.send("work", "Bob <bob@firm.example>", "Keys", 1)
	env.scan()
	id := func(query string) int64 {
		t.Helper()
		found, err := env.a.List(search.Filter{Query: query, Limit: 9})
		if err != nil || found.Total != 1 {
			t.Fatal(query, found, err)
		}
		return found.Items[0].ID
	}
	key := func(sender string) string {
		t.Helper()
		state, _ := env.a.State()
		for _, row := range state.Rows {
			if row.Sender == sender && row.Group == groups.Patterned {
				return row.Key
			}
		}
		t.Fatal("no row", sender)
		return ""
	}
	logins := env.srv.Logins()
	steps := []Step{
		{Do: "decide", Key: key("bot@x.example"), Account: 1, Action: "once", Seen: 4},
		{Do: "decide", Key: key("news@shop.example"), Account: 1, Action: "once", Seen: 3}, // one mail came after the click
		{Do: "archive", IDs: []int64{999999}},
		{Do: "delete", IDs: []int64{id("keys")}},
		{Do: "archive", IDs: []int64{id("lunch")}},
		{Do: "move", IDs: []int64{id("lunch")}},
	}
	results, err := env.a.Batch(steps)
	if err != nil || len(results) != 6 || results[0].Archived != 4 || results[3].Deleted != 1 || results[4].Archived != 1 {
		t.Fatal(results, err)
	}
	for i, bad := range []bool{false, true, true, false, false, true} {
		if (len(results[i].Errors) > 0) != bad {
			t.Error(i, results[i].Errors)
		}
	}
	if count := env.srv.Logins() - logins; count > 1 {
		t.Error("logins:", count)
	}
	env.count("work", "INBOX", 4)
	env.count("work", "Archive", 5)

	// Undo of all steps uses the connection that is still open.
	oneState, _ := env.a.State()
	logins, steps = env.srv.Logins(), nil
	for _, batch := range oneState.Batches {
		steps = append(steps, Step{Do: "undo", ID: batch.ID})
	}
	results, err = env.a.Batch(steps)
	if err != nil || len(results) != 3 || results[0].Restored+results[1].Restored+results[2].Restored != 6 {
		t.Fatal(results, err)
	}
	if count := env.srv.Logins() - logins; count != 0 {
		t.Error("logins:", count)
	}
	env.count("work", "INBOX", 10)
	// A broken connection gives a new login, and no error.
	logins = env.srv.Logins()
	session, release, err := env.a.Lease(oneState.Accounts[0])
	if err != nil {
		t.Fatal(err)
	}
	session.Close()
	release()
	if result, err := env.move("archive", []int64{id("lunch")}); err != nil || result.Archived != 1 || len(result.Errors) > 0 || env.srv.Logins()-logins != 1 {
		t.Fatal(result, err)
	}
	if env.a.EndBatch() != nil {
		t.Error("the batch is still open")
	}
	if _, err := env.a.Batch(nil); err == nil {
		t.Error("accepted an empty batch")
	}
}

// The queue also changes groups and removes decisions. Each step sees the work of the step before.
func TestBatchGroups(t *testing.T) {
	env := setup(t, imap.CapMove)
	env.send("work", bot, "Report number %d is ready", 4)
	env.send("work", "Shop <news@shop.example>", "Offer %d of the week for you", 4)
	env.scan()
	row := func(sender string) *groups.Row {
		t.Helper()
		state, _ := env.a.State()
		for _, oneRow := range state.Rows {
			if oneRow.Sender == sender {
				return oneRow
			}
		}
		t.Fatal("no row", sender)
		return nil
	}
	run := func(steps ...Step) {
		t.Helper()
		results, err := env.a.Batch(steps)
		for _, result := range results {
			if len(result.Errors) > 0 {
				err = errors.Join(err, errors.New(result.Errors[0]))
			}
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	run(Step{Do: "group", Sender: "bot@x.example", To: "Bank", Pattern: row("bot@x.example").Pattern}, Step{Do: "group", Sender: "news@shop.example", To: "Health"}, Step{Do: "group", Sender: "bot@x.example", To: "HR"})
	if oneRow, otherRow := row("bot@x.example"), row("news@shop.example"); oneRow.Group != groups.Protected || otherRow.Group != groups.Protected || otherRow.Reasons[0] != "Health" {
		t.Fatal(oneRow.Group, oneRow.Reasons, otherRow.Group, otherRow.Reasons)
	}
	ruleList, _ := env.st.Rules()
	if len(ruleList) != 1 {
		t.Fatal(ruleList)
	}
	word := func(name, oneWord string) rules.Forget {
		forget := rules.Forget{}
		forget.Word = &struct {
			Name, Word string
			Except     bool
		}{Name: name, Word: oneWord}
		return forget
	}
	run(Step{Do: "forget", Forget: rules.Forget{Rule: ruleList[0].ID}}, Step{Do: "forget", Forget: word("Health", "news@shop.example")}, Step{Do: "forget", Forget: word("HR", "bot@x.example")})
	if oneRow, otherRow := row("bot@x.example"), row("news@shop.example"); oneRow.Group != groups.Patterned || otherRow.Group != groups.Patterned {
		t.Fatal(oneRow.Group, otherRow.Group)
	}
	if results, err := env.a.Batch([]Step{{Do: "forget"}}); err != nil || len(results[0].Errors) != 1 {
		t.Fatal(results, err)
	}
}

// Many rows go to the mail server in one move. Each row keeps its own result and its own undo.
func TestBatchTogether(t *testing.T) {
	for _, caps := range [][]imap.Cap{{imap.CapMove, imap.CapUIDPlus}, {imap.CapUIDPlus}} {
		env := setup(t, caps...)
		for _, folder := range []string{"Archive"} {
			if err := env.srv.AddFolder("work", folder); err != nil {
				t.Fatal(err)
			}
		}
		for i := range 6 {
			env.send("work", fmt.Sprintf("Shop <news%d@shop.example>", i), "Offer %d of the week for you", 4)
		}
		env.scan()
		state, _ := env.a.State()
		var steps []Step
		for _, row := range state.Rows {
			if row.Group == groups.Patterned && len(steps) < 4 {
				steps = append(steps, Step{Do: "decide", Key: row.Key, Account: 1, Action: []string{"once", "always"}[len(steps)%2], Seen: 4})
			}
		}
		steps[1].Seen = 3 // one mail came after the click
		for i := range 6 {
			if from := fmt.Sprintf("news%d@shop.example", i); !slices.ContainsFunc(steps, func(step Step) bool { return strings.Contains(step.Key, from) }) {
				steps = append(steps, Step{Do: "rule", Rule: rules.Timed{Sender: from, Pattern: "**", Spam: true}})
			}
		}
		if count := together(steps); count != 4 {
			t.Fatal("together:", count, steps)
		}
		results, err := env.a.Batch(steps)
		if err != nil || len(results) != len(steps) {
			t.Fatal(results, err)
		}
		spam := 0
		for i, result := range results {
			spam += result.Spam
			if i < 4 && (result.Archived != 4) != (i == 1) || (len(result.Errors) > 0) != (i == 1) {
				t.Error(i, result.Archived, result.Errors)
			}
		}
		if spam != 4*(len(steps)-4) {
			t.Error("spam:", spam)
		}
		env.count("work", "Archive", 12)
		env.count("work", "INBOX", 4)
		if env.a.Queued() != 0 {
			t.Error("queued:", env.a.Queued())
		}
		state, _ = env.a.State()
		if len(state.Batches) != len(steps)-1 {
			t.Error("lines in the log:", len(state.Batches))
		}
		if oneResults, err := env.a.Batch([]Step{{Do: "undo", ID: state.Batches[0].ID}}); err != nil || oneResults[0].Restored != 4 {
			t.Error("undo of one row:", oneResults, err)
		}
	}
}
