package app

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/403-html/sheaf/internal/demo"
)

func TestThread(t *testing.T) {
	e := setup(t)
	put := func(folder, from, subj, refs string, hours int) {
		t.Helper()
		if refs != "" {
			refs = "References: " + refs + "\r\n"
		}
		if err := e.srv.Deliver("work", demo.Mail{Folder: folder, From: from, Subject: subj, Extra: refs, At: time.Now().Add(time.Duration(hours) * time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	put("", "Anna <anna@x.example>", "Lunch", "", -9)                                              // demo-1
	put("Sent", "me <work@demo.example>", "Re: Lunch", "<demo-1@example.com>", -8)                 // demo-2
	put("", "Anna <anna@x.example>", "Re: Lunch", "<demo-1@example.com> <demo-2@example.com>", -7) // demo-3
	put("", "Ben <ben@x.example>", "Other", "", -6)
	put("", "Eve <eve@x.example>", "Short id", "<com>", -5)
	e.scan()
	p, err := e.a.List(Filter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range p.Items {
		th, err := e.a.Thread(context.Background(), it.ID)
		if err != nil {
			t.Fatal(it.Subject, err)
		}
		want := 0
		if it.Name == "Anna" {
			want = 3
		}
		if len(th) != want {
			t.Fatal(it.Subject, fmt.Sprint(len(th)))
		}
		if want == 0 {
			continue
		}
		if th[0].Subject != "Lunch" || !th[1].Mine || th[2].Subject != "Re: Lunch" || th[2].ID > liveBase || th[1].ID < liveBase {
			t.Fatal(*th[0], *th[1], *th[2])
		}
		// The sent mail opens too, and shows the same conversation.
		if back, err := e.a.Thread(context.Background(), th[1].ID); err != nil || len(back) != 3 {
			t.Fatal(len(back), err)
		}
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, err := e.a.Thread(ctx, p.Items[2].ID); err == nil {
		t.Fatal("a closed page needs no answer")
	}
}

// A slow search for the conversation must not hold up the rest.
func TestThreadAlone(t *testing.T) {
	e := setup(t)
	for _, n := range []string{"Anna", "Ben"} {
		if err := e.srv.Deliver("work", demo.Mail{From: n + " <" + n + "@x.example>", Subject: "Hi", At: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	e.scan()
	p, err := e.a.List(Filter{Limit: 10})
	if err != nil || len(p.Items) != 2 {
		t.Fatal(err)
	}
	in := func(name string, f func() error) {
		t.Helper()
		done := make(chan error, 1)
		go func() { done <- f() }()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(name, err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal(name, "waits")
		}
	}
	read := func(i int) func() error { return func() error { _, _, err := e.a.Read(p.Items[i].ID); return err } }
	in("first", read(0))
	e.a.threads.mu.Lock() // a search runs
	ctx, cancel := context.WithCancel(context.Background())
	got := make(chan error, 1)
	go func() { _, err := e.a.Thread(ctx, p.Items[0].ID); got <- err }()
	in("other mail", read(1))
	e.a.reader.mu.Lock() // a slow folder
	in("loaded mail", read(0))
	e.a.reader.mu.Unlock()
	cancel()
	e.a.threads.mu.Unlock()
	if err := <-got; err != context.Canceled {
		t.Fatal(err)
	}
}
