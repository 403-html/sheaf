package app

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/search"
)

func TestThread(t *testing.T) {
	env := setup(t)
	put := func(folder, from, subj, refs string, hours int) {
		t.Helper()
		if refs != "" {
			refs = "References: " + refs + "\r\n"
		}
		if err := env.srv.Deliver("work", demo.Mail{Folder: folder, From: from, Subject: subj, Extra: refs, At: time.Now().Add(time.Duration(hours) * time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	put("", "Anna <anna@x.example>", "Lunch", "", -9)                                              // demo-1
	put("Sent", "me <work@demo.example>", "Re: Lunch", "<demo-1@example.com>", -8)                 // demo-2
	put("", "Anna <anna@x.example>", "Re: Lunch", "<demo-1@example.com> <demo-2@example.com>", -7) // demo-3
	put("", "Ben <ben@x.example>", "Other", "", -6)
	put("", "Eve <eve@x.example>", "Short id", "<com>", -5)
	env.scan()
	found, err := env.a.List(search.Filter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range found.Items {
		items, err := env.a.Thread(context.Background(), item.ID)
		if err != nil {
			t.Fatal(item.Subject, err)
		}
		want := 0
		if item.Name == "Anna" {
			want = 3
		}
		if len(items) != want {
			t.Fatal(item.Subject, fmt.Sprint(len(items)))
		}
		if want == 0 {
			continue
		}
		if items[0].Subject != "Lunch" || !items[1].Mine || items[2].Subject != "Re: Lunch" || items[2].ID > core.LiveBase || items[1].ID < core.LiveBase {
			t.Fatal(*items[0], *items[1], *items[2])
		}
		// The sent mail opens too, and shows the same conversation.
		if back, err := env.a.Thread(context.Background(), items[1].ID); err != nil || len(back) != 3 {
			t.Fatal(len(back), err)
		}
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, err := env.a.Thread(ctx, found.Items[2].ID); err == nil {
		t.Fatal("a closed page needs no answer")
	}
}

// A slow search for the conversation must not hold up the rest.
func TestThreadAlone(t *testing.T) {
	env := setup(t)
	for _, name := range []string{"Anna", "Ben"} {
		if err := env.srv.Deliver("work", demo.Mail{From: name + " <" + name + "@x.example>", Subject: "Hi", At: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	env.scan()
	found, err := env.a.List(search.Filter{Limit: 10})
	if err != nil || len(found.Items) != 2 {
		t.Fatal(err)
	}
	during := func(name string, step func() error) {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- step() }()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(name, err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal(name, "waits")
		}
	}
	read := func(i int) func() error {
		return func() error { _, _, err := env.a.Read(found.Items[i].ID); return err }
	}
	during("first", read(0))
	env.a.Threads.Mu.Lock() // a search runs
	ctx, cancel := context.WithCancel(context.Background())
	got := make(chan error, 1)
	go func() { _, err := env.a.Thread(ctx, found.Items[0].ID); got <- err }()
	during("other mail", read(1))
	env.a.Reader.Mu.Lock() // a slow folder
	during("loaded mail", read(0))
	env.a.Reader.Mu.Unlock()
	cancel()
	env.a.Threads.Mu.Unlock()
	if err := <-got; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
