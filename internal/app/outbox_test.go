package app

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/403-html/sheaf/internal/mailbox"
)

func TestOutbox(t *testing.T) {
	e, smtp := sendSetup(t)
	e.send("work", "Anna <anna@y.example>", "Plan %d", 1)
	e.send("work", "Air <no-reply@air.example>", "Your seat", 1)
	e.scan()
	count := func(want int) {
		t.Helper()
		if got, _ := smtp.Got(); len(got) != want {
			t.Fatalf("%d mails left, want %d", len(got), want)
		}
	}
	d := Draft{Account: 1, To: "Ben Fox <ben@x.example>", Subject: "Hi", Text: "Hello"}
	if _, err := e.a.Queue(Draft{Account: 1, To: "no address"}); err == nil || len(e.a.out.all) != 0 {
		t.Fatal("a bad mail must fail at once")
	}
	q, err := e.a.Queue(d)
	if err != nil {
		t.Fatal(err)
	}
	if !e.a.StopSend(q.ID) {
		t.Fatal("not stopped")
	}
	if s, err := e.a.WaitSend(context.Background(), q.ID); err != nil || s.Note != "" {
		t.Fatal(s, err)
	}
	e.a.Flush()
	count(0)

	q, _ = e.a.Queue(d)
	at := time.Now()
	e.a.Flush() // the program ends
	if count(1); time.Since(at) > 2*time.Second {
		t.Error("Flush must not wait")
	}
	if e.a.StopSend(q.ID) {
		t.Error("the mail is already out")
	}
	l, err := e.a.Contacts()
	if err != nil || !slices.Equal(l, []Contact{{"Ben Fox", "ben@x.example"}, {"Anna", "anna@y.example"}}) {
		t.Error(l, err)
	}

	// Nobody waits for this one, and the server refuses it. The text goes to the drafts.
	if _, err = e.a.Queue(Draft{Account: 1, To: "x@bad.example", Subject: "Lost?", Text: "Keep me"}); err != nil {
		t.Fatal(err)
	}
	e.a.Flush()
	count(1)
	e.count("work", "Drafts", 1)
}

func TestForwardFiles(t *testing.T) {
	e, smtp := sendSetup(t)
	e.scan()
	first := Draft{Account: 1, To: "me@example.com", Subject: "Files", Text: "Two files", Files: []mailbox.File{{Name: "a.txt", Data: []byte("first")}, {Name: "b.txt", Data: []byte("second")}}}
	if _, err := e.a.Send(first); err != nil {
		t.Fatal(err)
	}
	f, err := e.a.Folder(1, "Sent", "", 0)
	if err != nil || len(f.Items) != 1 {
		t.Fatal(f, err)
	}
	if _, err := e.a.Send(Draft{Account: 1, To: "ben@x.example", Subject: "Fwd: Files", Text: "See", Forward: f.Items[0].ID, Take: []int{1}}); err != nil {
		t.Fatal(err)
	}
	got, _ := smtp.Got()
	if m := got[1]; !strings.Contains(m, "b.txt") || strings.Contains(m, "a.txt") || strings.Contains(m, "In-Reply-To") {
		t.Error(m)
	}
	if _, err := e.a.Send(Draft{Account: 1, To: "ben@x.example", Forward: f.Items[0].ID, Take: []int{7}}); err == nil {
		t.Error("a missing file must stop the mail")
	}
}
