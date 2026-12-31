package app

import (
	"context"
	"testing"
	"time"
)

func TestNews(t *testing.T) {
	old := watchFirst
	watchFirst = 0
	t.Cleanup(func() { watchFirst = old })
	e := setup(t)
	t.Cleanup(e.a.unwatch)
	n, err := e.a.News(context.Background(), -1)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(700 * time.Millisecond) // both accounts connect
	short, stop := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer stop()
	if same, _ := e.a.News(short, n); same != n {
		t.Fatal("news without new mail")
	}
	time.AfterFunc(200*time.Millisecond, func() { e.send("private", "a@b.example", "Hello %d", 1) })
	start := time.Now()
	long, stop2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop2()
	if got, err := e.a.News(long, n); err != nil || got == n {
		t.Fatal("no news for a new mail", got, err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatal("too slow", d)
	}
	e.a.unwatch()
	if len(e.a.watch.open) != 0 {
		t.Fatal("the watch did not end")
	}
}
