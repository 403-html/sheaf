package app

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/403-html/sheaf/internal/compose"
	"github.com/403-html/sheaf/internal/mailbox"
)

func TestOutbox(t *testing.T) {
	env, smtp := sendSetup(t)
	env.send("work", "Anna <anna@y.example>", "Plan %d", 1)
	env.send("work", "Air <no-reply@air.example>", "Your seat", 1)
	env.scan()
	count := func(want int) {
		t.Helper()
		if got, _ := smtp.Got(); len(got) != want {
			t.Fatalf("%d mails left, want %d", len(got), want)
		}
	}
	draft := compose.Draft{Account: 1, To: "Ben Fox <ben@x.example>", Subject: "Hi", Text: "Hello"}
	for range 2 { // the first try leaves nothing behind
		if _, err := env.a.Queue(compose.Draft{Account: 1, Draft: 5, To: "no address"}); err == nil || strings.Contains(err.Error(), "on its way") {
			t.Fatal("a bad mail must fail at once:", err)
		}
	}
	queued, err := env.a.Queue(draft)
	if err != nil {
		t.Fatal(err)
	}
	if !env.a.StopSend(queued.ID) {
		t.Fatal("not stopped")
	}
	if sent, err := env.a.WaitSend(context.Background(), queued.ID); err != nil || sent.Note != "" {
		t.Fatal(sent, err)
	}
	env.a.Flush()
	count(0)

	queued, _ = env.a.Queue(draft)
	now := time.Now()
	env.a.Flush() // the program ends
	if count(1); time.Since(now) > 2*time.Second {
		t.Error("Flush must not wait")
	}
	if env.a.StopSend(queued.ID) {
		t.Error("the mail is already out")
	}
	contacts, err := env.a.Contacts()
	if err != nil || !slices.Equal(contacts, []compose.Contact{{Name: "Ben Fox", Addr: "ben@x.example"}, {Name: "Anna", Addr: "anna@y.example"}}) {
		t.Error(contacts, err)
	}

	// Nobody waits for this one, and the server refuses it. The text goes to the drafts.
	if _, err = env.a.Queue(compose.Draft{Account: 1, To: "x@bad.example", Subject: "Lost?", Text: "Keep me"}); err != nil {
		t.Fatal(err)
	}
	env.a.Flush()
	count(1)
	env.count("work", "Drafts", 1)
}

// noPassword is a program that cannot log in, like one without a connection.
type noPassword struct{ secrets }

func (noPassword) Get(string) (string, error) { return "", errors.New("no connection") }

func TestUnsentMailIsNotLost(t *testing.T) {
	env, smtp := sendSetup(t)
	env.scan()
	offline := New(env.st, noPassword{}, true)
	draft := compose.Draft{Account: 1, To: "ben@x.example", Subject: "Lost?", Text: "Keep me", Files: []mailbox.File{{Name: "a.txt", Data: []byte("first")}}}
	if _, err := offline.Queue(draft); err != nil {
		t.Fatal(err)
	}
	offline.Flush() // the page is closed and the program ends
	if got, _ := smtp.Got(); len(got) != 0 {
		t.Fatal("sent without a password")
	}
	env.count("work", "Drafts", 0)

	env.scan() // the next start, with a connection
	env.count("work", "Drafts", 1)
	env.scan()
	env.count("work", "Drafts", 1)
	if kept, err := env.st.Unsaved(1); err != nil || len(kept) != 0 {
		t.Error("still on the computer:", kept, err)
	}
}

// A server that takes the connection and then says nothing must not hold the end of the program, or cost the mail.
func TestServerHangsAtTheEnd(t *testing.T) {
	env, _ := sendSetup(t)
	env.scan()
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	accounts, err := env.st.Accounts()
	if err != nil {
		t.Fatal(err)
	}
	accounts[0].SMTPPort = silent.Addr().(*net.TCPAddr).Port
	if err := env.a.SetSending(accounts[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := env.a.Queue(compose.Draft{Account: 1, To: "ben@x.example", Subject: "Lost?", Text: "Keep me"}); err != nil {
		t.Fatal(err)
	}
	env.a.MaxFlush = 100 * time.Millisecond
	env.a.Flush()
	env.scan() // the next start
	env.count("work", "Drafts", 1)
}

func TestForwardFiles(t *testing.T) {
	env, smtp := sendSetup(t)
	env.scan()
	first := compose.Draft{Account: 1, To: "me@example.com", Subject: "Files", Text: "Two files", Files: []mailbox.File{{Name: "a.txt", Data: []byte("first")}, {Name: "b.txt", Data: []byte("second")}}}
	if _, err := env.mail(first); err != nil {
		t.Fatal(err)
	}
	found, err := env.a.Folder(1, "Sent", "", 0)
	if err != nil || len(found.Items) != 1 {
		t.Fatal(found, err)
	}
	if _, err := env.mail(compose.Draft{Account: 1, To: "ben@x.example", Subject: "Fwd: Files", Text: "See", Forward: found.Items[0].ID, Take: []int{1}}); err != nil {
		t.Fatal(err)
	}
	got, _ := smtp.Got()
	if mark := got[1]; !strings.Contains(mark, "b.txt") || strings.Contains(mark, "a.txt") || strings.Contains(mark, "In-Reply-To") {
		t.Error(mark)
	}
	if _, err := env.mail(compose.Draft{Account: 1, To: "ben@x.example", Forward: found.Items[0].ID, Take: []int{7}}); err == nil {
		t.Error("a missing file must stop the mail")
	}
}
