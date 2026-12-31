package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"
)

func TestBatch(t *testing.T) {
	e := setup(t, imap.CapMove, imap.CapUIDPlus)
	for _, f := range []string{"Archive", "Firm"} {
		if err := e.srv.AddFolder("work", f); err != nil {
			t.Fatal(err)
		}
	}
	e.send("work", bot, "Report number %d is ready", 4)
	e.send("work", "Shop <news@shop.example>", "Offer %d of the week for you", 4)
	e.send("work", "Ann <ann@firm.example>", "Lunch", 1)
	e.send("work", "Bob <bob@firm.example>", "Keys", 1)
	e.scan()
	id := func(q string) int64 {
		t.Helper()
		p, err := e.a.List(Filter{Query: q, Limit: 9})
		if err != nil || p.Total != 1 {
			t.Fatal(q, p, err)
		}
		return p.Items[0].ID
	}
	key := func(sender string) string {
		t.Helper()
		s, _ := e.a.State()
		for _, r := range s.Rows {
			if r.Sender == sender && r.Group == Patterned {
				return r.Key
			}
		}
		t.Fatal("no row", sender)
		return ""
	}
	logins := e.srv.Logins()
	steps := []Step{
		{Do: "decide", Key: key("bot@x.example"), Account: 1, Action: "once", Seen: 4},
		{Do: "decide", Key: key("news@shop.example"), Account: 1, Action: "once", Seen: 3}, // one mail came after the click
		{Do: "archive", IDs: []int64{999999}},
		{Do: "delete", IDs: []int64{id("keys")}},
		{Do: "archive", IDs: []int64{id("lunch")}},
		{Do: "move", IDs: []int64{id("lunch")}},
	}
	rs, err := e.a.Batch(steps)
	if err != nil || len(rs) != 6 || rs[0].Archived != 4 || rs[3].Deleted != 1 || rs[4].Archived != 1 {
		t.Fatal(rs, err)
	}
	for i, bad := range []bool{false, true, true, false, false, true} {
		if (len(rs[i].Errors) > 0) != bad {
			t.Error(i, rs[i].Errors)
		}
	}
	if n := e.srv.Logins() - logins; n > 1 {
		t.Error("logins:", n)
	}
	e.count("work", "INBOX", 4)
	e.count("work", "Archive", 5)

	// Undo of all steps uses the connection that is still open.
	s, _ := e.a.State()
	logins, steps = e.srv.Logins(), nil
	for _, b := range s.Batches {
		steps = append(steps, Step{Do: "undo", ID: b.ID})
	}
	rs, err = e.a.Batch(steps)
	if err != nil || len(rs) != 3 || rs[0].Restored+rs[1].Restored+rs[2].Restored != 6 {
		t.Fatal(rs, err)
	}
	if n := e.srv.Logins() - logins; n != 0 {
		t.Error("logins:", n)
	}
	e.count("work", "INBOX", 10)
	// A broken connection gives a new login, and no error.
	logins = e.srv.Logins()
	e.a.pool.open[1].Close()
	if r, err := e.a.ArchiveMails([]int64{id("lunch")}); err != nil || r.Archived != 1 || len(r.Errors) > 0 || e.srv.Logins()-logins != 1 {
		t.Fatal(r, err)
	}
	e.a.rest()
	if len(e.a.pool.open) != 0 {
		t.Error("an unused connection is still open")
	}
	if e.a.batch != nil {
		t.Error("the batch is still open")
	}
	if _, err := e.a.Batch(nil); err == nil {
		t.Error("accepted an empty batch")
	}
}

// The queue also changes groups and removes decisions. Each step sees the work of the step before.
func TestBatchGroups(t *testing.T) {
	e := setup(t, imap.CapMove)
	e.send("work", bot, "Report number %d is ready", 4)
	e.send("work", "Shop <news@shop.example>", "Offer %d of the week for you", 4)
	e.scan()
	row := func(sender string) *Row {
		t.Helper()
		s, _ := e.a.State()
		for _, r := range s.Rows {
			if r.Sender == sender {
				return r
			}
		}
		t.Fatal("no row", sender)
		return nil
	}
	run := func(steps ...Step) {
		t.Helper()
		rs, err := e.a.Batch(steps)
		for _, r := range rs {
			if len(r.Errors) > 0 {
				err = errors.Join(err, errors.New(r.Errors[0]))
			}
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	run(Step{Do: "group", Sender: "bot@x.example", To: "Bank", Pattern: row("bot@x.example").Pattern}, Step{Do: "group", Sender: "news@shop.example", To: "Health"}, Step{Do: "group", Sender: "bot@x.example", To: "HR"})
	if b, s := row("bot@x.example"), row("news@shop.example"); b.Group != Protected || s.Group != Protected || s.Reasons[0] != "Health" {
		t.Fatal(b.Group, b.Reasons, s.Group, s.Reasons)
	}
	rules, _ := e.st.Rules()
	if len(rules) != 1 {
		t.Fatal(rules)
	}
	word := func(name, w string) Forget {
		f := Forget{}
		f.Word = &struct {
			Name, Word string
			Except     bool
		}{Name: name, Word: w}
		return f
	}
	run(Step{Do: "forget", Forget: Forget{Rule: rules[0].ID}}, Step{Do: "forget", Forget: word("Health", "news@shop.example")}, Step{Do: "forget", Forget: word("HR", "bot@x.example")})
	if b, s := row("bot@x.example"), row("news@shop.example"); b.Group != Patterned || s.Group != Patterned {
		t.Fatal(b.Group, s.Group)
	}
	if rs, err := e.a.Batch([]Step{{Do: "forget"}}); err != nil || len(rs[0].Errors) != 1 {
		t.Fatal(rs, err)
	}
}

// Many rows go to the mail server in one move. Each row keeps its own result and its own undo.
func TestBatchTogether(t *testing.T) {
	for _, caps := range [][]imap.Cap{{imap.CapMove, imap.CapUIDPlus}, {imap.CapUIDPlus}} {
		e := setup(t, caps...)
		for _, f := range []string{"Archive"} {
			if err := e.srv.AddFolder("work", f); err != nil {
				t.Fatal(err)
			}
		}
		for i := range 6 {
			e.send("work", fmt.Sprintf("Shop <news%d@shop.example>", i), "Offer %d of the week for you", 4)
		}
		e.scan()
		s, _ := e.a.State()
		var steps []Step
		for _, r := range s.Rows {
			if r.Group == Patterned && len(steps) < 4 {
				steps = append(steps, Step{Do: "decide", Key: r.Key, Account: 1, Action: []string{"once", "always"}[len(steps)%2], Seen: 4})
			}
		}
		steps[1].Seen = 3 // one mail came after the click
		for i := range 6 {
			if from := fmt.Sprintf("news%d@shop.example", i); !slices.ContainsFunc(steps, func(q Step) bool { return strings.Contains(q.Key, from) }) {
				steps = append(steps, Step{Do: "rule", Rule: Timed{Sender: from, Pattern: "**", Spam: true}})
			}
		}
		if n := together(steps); n != 4 {
			t.Fatal("together:", n, steps)
		}
		rs, err := e.a.Batch(steps)
		if err != nil || len(rs) != len(steps) {
			t.Fatal(rs, err)
		}
		spam := 0
		for i, r := range rs {
			spam += r.Spam
			if i < 4 && (r.Archived != 4) != (i == 1) || (len(r.Errors) > 0) != (i == 1) {
				t.Error(i, r.Archived, r.Errors)
			}
		}
		if spam != 4*(len(steps)-4) {
			t.Error("spam:", spam)
		}
		e.count("work", "Archive", 12)
		e.count("work", "INBOX", 4)
		if e.a.Queued() != 0 {
			t.Error("queued:", e.a.Queued())
		}
		s, _ = e.a.State()
		if len(s.Batches) != len(steps)-1 {
			t.Error("lines in the log:", len(s.Batches))
		}
		if r, err := e.a.Batch([]Step{{Do: "undo", ID: s.Batches[0].ID}}); err != nil || r[0].Restored != 4 {
			t.Error("undo of one row:", r, err)
		}
	}
}
