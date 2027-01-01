package core

import (
	"slices"
	"testing"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/store"
)

func TestLiveMails(t *testing.T) {
	all := &live{}
	first, second := &Item{Account: 1, Msg: &classify.Msg{UID: 1}}, &Item{Account: 2, Msg: &classify.Msg{UID: 1}}
	all.Add(first)
	all.Add(second)
	if first.ID == second.ID || first.ID <= LiveBase {
		t.Fatal(first.ID, second.ID)
	}
	again := &Item{Account: 1, Msg: &classify.Msg{UID: 1}}
	if all.Add(again); again.ID != first.ID {
		t.Error("the same mail needs the same number")
	}
	all.Flag([]int64{first.ID}, false, true)
	if got := all.get(first.ID); !got.Flagged || got.Seen || again.Flagged {
		t.Error("only a copy gets the star", got)
	}
	all.Flag([]int64{first.ID, 5}, true, true)
	if got := all.get(first.ID); !got.Flagged || !got.Seen {
		t.Error(got)
	}
	all.Forget(1)
	if all.get(first.ID) != nil || all.get(second.ID) == nil {
		t.Error("only the mails of the removed account go")
	}
}

func TestAnswersAway(t *testing.T) {
	body := &mailbox.Body{ReplyTo: []string{"Shop <help@mail.shop.example>", "x@other.example", "broken"}}
	if got := AnswersAway(&Item{Addr: "a@shop.example"}, body); !slices.Equal(got, []string{"x@other.example"}) {
		t.Error(got)
	}
}

func TestCount(t *testing.T) {
	res := &Result{}
	for to, count := range map[int]int{store.ToArchive: 1, store.ToTrash: 2, store.ToSpam: 3, store.ToFolder: 4} {
		res.Count(to, count)
	}
	if res.Archived != 1 || res.Deleted != 2 || res.Spam != 3 || res.Filed != 4 {
		t.Error(res)
	}
}

// Protected mail stays, but "all other mail" of a sender in spam takes all.
func TestStaying(t *testing.T) {
	guarded := map[*classify.Msg]bool{{}: true}
	row := &groups.Row{Guarded: guarded}
	for pat, want := range map[string]int{pattern.Rest: 0, "order *": 1} {
		row.Pattern = pat
		if got := (&Core{}).staying(row, Ask{To: store.ToSpam}); len(got) != want {
			t.Errorf("%s: %d mails stay", pat, len(got))
		}
	}
}

// The connections close after a quiet time, but not during a task.
func TestRest(t *testing.T) {
	server, err := demo.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	if err := server.AddUser("me"); err != nil {
		t.Fatal(err)
	}
	session, err := mailbox.Open(mailbox.Config{Host: "127.0.0.1", Port: server.Port, Security: "insecure", Username: "me", Password: demo.Password})
	if err != nil {
		t.Fatal(err)
	}
	engine := &Core{}
	engine.pool.open = map[int64]*mailbox.Session{1: session}
	engine.Working.Lock()
	engine.rest()
	if len(engine.pool.open) != 1 {
		t.Error("the task still needs them")
	}
	engine.Working.Unlock()
	engine.rest()
	if len(engine.pool.open) != 0 || session.Alive() {
		t.Error("nobody needs them now")
	}
}

func TestPurpose(t *testing.T) {
	spam := []string{"Junk", "Werbung"}
	for want, folder := range map[string]mailbox.Role{
		mailbox.RoleSpam: {Name: "Werbung"}, mailbox.RoleArchive: {Name: "Old"}, mailbox.RoleSent: {Name: "Sent", Role: mailbox.RoleSent}, "": {Name: "Spam", Role: mailbox.RoleSpam},
	} {
		if got := purpose(folder, "Old", spam); got != want {
			t.Errorf("%s: %q, want %q", folder.Name, got, want)
		}
	}
}
