package app

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/moves"
	"github.com/403-html/sheaf/internal/rules"
	"github.com/403-html/sheaf/internal/store"
)

func (e *env) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) put(mail demo.Mail) {
	e.t.Helper()
	if mail.At.IsZero() {
		mail.At = time.Now()
	}
	e.must(e.srv.Deliver("work", mail))
}

// groupOf is the group of the newest mail of a sender, or 0.
func (e *env) groupOf(sender string) int {
	e.t.Helper()
	state, err := e.a.State()
	e.must(err)
	for _, row := range state.Rows {
		if row.Sender == sender {
			return row.Group
		}
	}
	return 0
}

func TestMarkSender(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.put(demo.Mail{From: "PayPal <c@paypa1.com>", Subject: "Hello"})
	env.put(demo.Mail{From: "Anna Fox <anna.fox@home.example>", Subject: "Lunch"})
	env.scan()
	if got := env.groupOf("c@paypa1.com"); got != groups.Suspicious {
		t.Fatal("group", got)
	}
	env.decide(groups.Suspicious, 0, store.MarkChecked)
	if got := env.groupOf("c@paypa1.com"); got == groups.Suspicious {
		t.Error("the user checked this sender")
	}
	env.decide(groups.People, 0, store.MarkAutomated)
	if got := env.groupOf("anna.fox@home.example"); got == groups.People {
		t.Error("the user said that this is a machine")
	}
	// Both decisions can go again.
	for sender, mark := range map[string]string{"c@paypa1.com": store.MarkChecked, "anna.fox@home.example": store.MarkAutomated} {
		_, err := env.step(Step{Do: "forget", Forget: rules.Forget{Mark: &store.Mark{Kind: "work", Sender: sender, Mark: mark}}})
		env.must(err)
	}
	if env.groupOf("c@paypa1.com") != groups.Suspicious || env.groupOf("anna.fox@home.example") != groups.People {
		t.Error("the marks are still there")
	}
}

func TestDecideToSpamAndBack(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.put(demo.Mail{From: "PayPal <c@paypa1.com>", Subject: "Hello"})
	env.scan()
	if result := env.decide(groups.Suspicious, 0, store.DoSpam); result.Spam != 1 {
		t.Fatal(result)
	}
	env.count("work", "Spam", 1)
	env.scan()
	if result := env.decide(groups.Spam, 1, "inbox"); result.Restored != 1 {
		t.Fatal(result)
	}
	env.count("work", "INBOX", 1)
	if _, err := env.a.DecideStep(moves.Request{Key: "gone", Action: "once"}); !errors.Is(err, core.ErrStale) {
		t.Error(err)
	}
}

// Mail from spam comes back, but the page hears that the connection is broken.
func TestRescueWithoutConnection(t *testing.T) {
	env := setup(t, imap.CapMove)
	env.put(demo.Mail{Folder: "Spam", From: "a@junk.example", Subject: "Hello"})
	env.scan()
	ids := env.ids(groups.Spam)
	env.a.HangUp()
	env.a.Secrets = noPassword{}
	if result, err := env.move("toinbox", ids); err == nil || result.Restored != 0 || !strings.HasPrefix(err.Error(), "work: ") {
		t.Error(result, err)
	}
}

func TestUndoOfMissingMail(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	if restored, missing, err := env.undo(99); restored+missing != 0 || err == nil || err.Error() != core.ErrStale.Error() {
		t.Error("the entry is gone", restored, missing, err)
	}
	empty, err := env.st.NewBatch(1, "x", "", false, store.ToArchive)
	env.must(err)
	if restored, missing, err := env.undo(empty); restored+missing != 0 || err != nil {
		t.Error("no mail to put back", restored, missing, err)
	}
	env.must(env.st.DropEmpty(1))
	env.send("work", bot, "Report number %d is ready", 4)
	env.scan()
	env.decide(groups.Patterned, 1, "once")
	account := env.work()
	session, release, err := env.a.Lease(account)
	env.must(err)
	box, err := session.Folder("Archive", false)
	env.must(err)
	for uid := range box.All { // another mail program moves one of them
		_, _, err = session.Transfer([]uint32{uid}, "Trash")
		env.must(err)
		break
	}
	release()
	state, _ := env.a.State()
	if restored, missing, err := env.undo(state.Batches[0].ID); restored != 3 || missing != 1 || err != nil {
		t.Error(restored, missing, err)
	}
}

func TestWidenRule(t *testing.T) {
	env := setup(t)
	env.must(env.st.SetRule(store.Rule{Account: 1, Sender: "a@shop.example", Pattern: "order *", Action: store.DoKeep}))
	env.must(env.st.SetRule(store.Rule{Account: 2, Sender: "b@shop.example", Pattern: "order *", Action: store.DoKeep}))
	list, _ := env.st.Rules()
	i := slices.IndexFunc(list, func(rule store.Rule) bool { return rule.Account == 2 })
	env.must(env.a.WidenRule(list[i].ID))
	list, _ = env.st.Rules()
	for _, rule := range list {
		if want := map[string]int64{"a@shop.example": 1, "b@shop.example": 0}[rule.Sender]; rule.Account != want {
			t.Error(rule)
		}
	}
	if err := env.a.WidenRule(99); !errors.Is(err, core.ErrStale) {
		t.Error(err)
	}
}

func TestForgetWord(t *testing.T) {
	env := setup(t)
	env.must(env.st.SetBuiltin("Bank", classify.Builtin{Also: []string{"one.example", "two.example"}, Except: []string{"three.example", "one.example"}}))
	forget := func(name, word string, isExcept bool) error {
		one := rules.Forget{}
		one.Word = &struct {
			Name, Word string
			Except     bool
		}{name, word, isExcept}
		_, err := env.step(Step{Do: "forget", Forget: one})
		return err
	}
	env.must(forget("Bank", "one.example", true))
	env.must(forget("Bank", "two.example", false))
	policy, _ := env.st.Policy()
	if bank := policy["Bank"]; !slices.Equal(bank.Also, []string{"one.example"}) || !slices.Equal(bank.Except, []string{"three.example"}) {
		t.Error(bank)
	}
	if forget("own9", "x", false) == nil {
		t.Error("this group is gone")
	}
}

func TestGroupThatIsOff(t *testing.T) {
	env := setup(t)
	env.send("work", bot, "Report number %d is ready", 4)
	env.scan()
	env.must(env.st.SetBuiltin("Bank", classify.Builtin{Off: true}))
	_, row := env.row(groups.Patterned)
	for _, pat := range []string{"", row.Pattern} {
		if err := env.a.SetPatternGroup(row.Sender, pat, "Bank"); err == nil || err.Error() != "Bank is off in Rules" {
			t.Errorf("%q: %v", pat, err)
		}
	}
}

// A sender goes to another group, although an entry or the kind of its mail says something else.
func TestGroupWinsOverOldGroup(t *testing.T) {
	env := setup(t)
	env.must(env.st.SetBuiltin("Bank", classify.Builtin{Auto: true, Also: []string{"money.example"}}))
	env.put(demo.Mail{From: "Info <info@money.example>", Subject: "Hello"})
	env.scan()
	env.must(env.a.SetPatternGroup("info@money.example", "", "HR"))
	if _, row := env.row(groups.Protected); row.Reasons[0] != "HR" {
		t.Error(row.Reasons)
	}
	policy, _ := env.st.Policy()
	if !slices.Contains(policy["Bank"].Except, "info@money.example") {
		t.Error(policy["Bank"])
	}
}

func TestTooManyGroups(t *testing.T) {
	env := setup(t)
	var err error
	count := 0
	for ; err == nil && count < 1000; count++ {
		_, err = env.a.SaveGroup(rules.GroupEdit{Title: "Group " + strings.Repeat("x", count%20) + string(rune('a'+count/20))})
	}
	if err == nil || err.Error() != "There are too many groups" {
		t.Fatal(count, err)
	}
	if _, err := env.a.Import(rules.Import{File: `{"sheaf":1,"groups":{"own1":{"title":"One more"}}}`, Groups: true}); err == nil {
		t.Error("a file must not add one more")
	}
}

// Without the groups, the rules for them are skipped. A rule with another action is changed.
func TestImportOnlyRules(t *testing.T) {
	env := setup(t)
	env.must(env.st.SetRule(store.Rule{Sender: "a@shop.example", Pattern: "order *", Action: store.DoKeep}))
	file := `{"sheaf":1,"groups":{"own1":{"title":"Trips"},"Bank":{}},"rules":[
		{"sender":"a@shop.example","pattern":"order *","action":"archive"},
		{"sender":"a@shop.example","pattern":"trip *","action":"group:own1"}]}`
	view, err := env.a.Import(rules.Import{File: file, Rules: true, Do: true})
	if err != nil || view.Other != 1 || view.Skipped != 1 || view.Rules != 0 || len(view.Groups) != 0 {
		t.Fatalf("%+v %v", view, err)
	}
	if list, _ := env.st.Rules(); len(list) != 1 || list[0].Action != store.DoArchive {
		t.Error(list)
	}
}

func TestEditToGroup(t *testing.T) {
	env := setup(t)
	env.send("work", bot, "Report number %d is ready", 4)
	env.scan()
	env.must(env.st.SetRule(store.Rule{Account: 1, Sender: "bot@x.example", Pattern: "? **", Action: store.DoArchive}))
	list, _ := env.st.Rules()
	_, err := env.a.EditRule(rules.RuleEdit{ID: list[0].ID, Account: 1, Pattern: "? **", Action: groups.ToGroup + "HR"})
	env.must(err)
	list, _ = env.st.Rules()
	if len(list) != 1 || list[0].Account != 0 || list[0].Pattern != "**" {
		t.Error(list)
	}
}

// A broad rule with the same action already does the work of a new, narrow one.
func TestEditInsideBroadRule(t *testing.T) {
	env := setup(t)
	env.send("work", bot, "Report number %d is ready", 4)
	env.scan()
	env.must(env.st.SetRule(store.Rule{Sender: "bot@x.example", Pattern: "report **", Action: store.DoKeep}))
	result, err := env.a.EditRule(rules.RuleEdit{Sender: "bot@x.example", Pattern: "report number * is ready", Action: store.DoKeep})
	list, _ := env.st.Rules()
	if err != nil || len(result.Errors) > 0 || len(list) != 1 || list[0].Pattern != "report **" {
		t.Error(result, err, list)
	}
}

// A person on your list becomes a machine when you make a rule for the mails.
func TestPersonBecomesMachine(t *testing.T) {
	env := setup(t)
	env.must(env.st.SetBuiltin(classify.NamePeople, classify.Builtin{Also: []string{"bot@x.example"}}))
	env.send("work", bot, "Report number %d is ready", 4)
	env.scan()
	_, err := env.a.EditRule(rules.RuleEdit{Sender: "bot@x.example", Pattern: "report **", Action: store.DoKeep})
	env.must(err)
	if policy, _ := env.st.Policy(); len(policy[classify.NamePeople].Also) != 0 {
		t.Error(policy[classify.NamePeople])
	}
}

func TestPreviewOfSubject(t *testing.T) {
	env := setup(t)
	env.send("work", bot, "Report number %d is ready", 9)
	env.put(demo.Mail{From: bot, Subject: "Other thing"})
	env.put(demo.Mail{From: bot, Subject: "Other thing"})
	env.scan()
	view, err := env.a.PreviewPattern("bot@x.example", "Report number 7 is ready", "", 1)
	if err != nil || strings.Join(view.Words, " ") != "report number * is ready" || len(view.Holes) != 1 || view.Count != 9 || view.Total != 11 {
		t.Fatalf("%+v %v", view, err)
	}
	if len(view.Examples) != 6 || !slices.Equal(view.Stay, []string{"Other thing"}) {
		t.Error("a short list without doubles", view.Examples, view.Stay)
	}
}

func TestMakePattern(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	env.send("work", bot, "Report number %d is ready", 4)
	env.scan()
	make := func(pat, action string, account int64) (*core.Result, error) {
		return env.a.MakePattern("bot@x.example", pat, action, account)
	}
	if result, err := make("report number * is ready", store.DoKeep, 0); err != nil || result.Archived != 0 {
		t.Error("keep moves no mail", result, err)
	}
	if result, err := make("other * words", store.DoArchive, 0); err != nil || result.Archived != 0 {
		t.Error("no mail fits", result, err)
	}
	if _, err := make("report **", store.DoArchive, 77); err == nil {
		t.Error("unknown account")
	}
	if _, err := env.a.MakePattern("nobody@x.example", "**", store.DoSpam, 0); err == nil {
		t.Error("no mail of this sender")
	}
	env.must(env.a.SetSending(store.Account{ID: 1, SMTPHost: "127.0.0.1", SMTPPort: 1, SMTPSecurity: "tls", FromAddr: "bot@x.example"}))
	if _, err := make("**", store.DoSpam, 0); err == nil || err.Error() != "This is your own address" {
		t.Error(err)
	}
	env.count("work", "INBOX", 4)
}

func TestTimedChecks(t *testing.T) {
	env := setup(t)
	env.send("work", bot, "Report number %d is ready", 4)
	env.scan()
	_, row := env.row(groups.Patterned)
	if _, err := env.a.TimedStep(rules.Timed{Sender: row.Sender, Pattern: row.Pattern, Spam: true, Days: 5}); err == nil {
		t.Error("spam has no days")
	}
}

func TestSweepOfOneAccount(t *testing.T) {
	env := setup(t, imap.CapMove, imap.CapUIDPlus)
	for _, user := range []string{"work", "private"} {
		env.must(env.srv.Deliver(user, demo.Mail{Folder: "Spam", From: "Pills <a@junk.example>", Subject: "Cheap pills number 5 today"}))
	}
	env.scan()
	draft := rules.SweepDraft{Field: "any", Pattern: "Cheap PILLS number 7 today", Typed: true, Account: 1}
	view, err := env.a.PreviewSweep(draft)
	if err != nil || view.Count != 1 || view.Total != 1 || strings.Join(view.Words, " ") != "cheap pills number * today" {
		t.Fatalf("%+v %v", view, err)
	}
	if _, err := env.a.PreviewSweep(rules.SweepDraft{Field: "any", Pattern: "", Typed: true}); err == nil {
		t.Error("a typed rule needs a word")
	}
	draft.Account = 77
	if _, err := env.a.MakeSweep(draft); err == nil {
		t.Error("unknown account")
	}
	draft.Account = 1
	env.a.HangUp()
	env.a.Secrets = noPassword{}
	if result, err := env.a.MakeSweep(draft); err != nil || len(result.Errors) != 1 || !strings.HasPrefix(result.Errors[0], "work: ") {
		t.Error("the page must know which account failed", result, err)
	}
	env.a.Secrets = secrets{}
	env.scan() // the rule is saved, so the next scan does it
	env.count("work", "Spam", 0)
	env.count("private", "Spam", 1)
	state, _ := env.a.State()
	if !strings.HasPrefix(state.Batches[0].Title, "Any sender: ") {
		t.Error(state.Batches[0].Title)
	}
}
