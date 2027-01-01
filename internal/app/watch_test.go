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
	env := setup(t)
	t.Cleanup(env.a.unwatch)
	count, err := env.a.News(context.Background(), -1)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(700 * time.Millisecond) // both accounts connect
	short, stop := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer stop()
	if same, _ := env.a.News(short, count); same != count {
		t.Fatal("news without new mail")
	}
	time.AfterFunc(200*time.Millisecond, func() { env.send("private", "a@b.example", "Hello %d", 1) })
	start := time.Now()
	long, stop2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop2()
	if got, err := env.a.News(long, count); err != nil || got == count {
		t.Fatal("no news for a new mail", got, err)
	}
	if wait := time.Since(start); wait > 3*time.Second {
		t.Fatal("too slow", wait)
	}
	env.a.unwatch()
	if len(env.a.watch.open) != 0 {
		t.Fatal("the watch did not end")
	}
}
