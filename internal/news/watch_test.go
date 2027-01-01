package news

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/store"
)

type secrets struct{}

func (secrets) Get(string) (string, error) { return demo.Password, nil }
func (secrets) Set(string, string) error   { return nil }
func (secrets) Delete(string) error        { return nil }

func TestNews(t *testing.T) {
	old := watchFirst
	watchFirst = 0
	t.Cleanup(func() { watchFirst = old })
	srv, err := demo.Start()
	if err != nil {
		t.Fatal(err)
	}
	storage, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { storage.Close(); srv.Close() })
	for _, key := range []string{"work", "private"} {
		account := &store.Account{Name: key, Kind: key, Host: "127.0.0.1", Port: srv.Port, Security: "tls", Username: key}
		if err := errors.Join(srv.AddUser(key), storage.AddAccount(account)); err != nil {
			t.Fatal(err)
		}
	}
	watcher := &Watcher{Core: core.New(storage, secrets{}, true)}
	t.Cleanup(watcher.Unwatch)
	count, err := watcher.News(context.Background(), -1)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(700 * time.Millisecond) // both accounts connect
	short, stop := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer stop()
	if same, _ := watcher.News(short, count); same != count {
		t.Fatal("news without new mail")
	}
	sent := make(chan error, 1)
	time.AfterFunc(200*time.Millisecond, func() { sent <- srv.Deliver("private", demo.Mail{From: "a@b.example", Subject: "Hello"}) })
	start := time.Now()
	long, stop2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop2()
	if got, err := watcher.News(long, count); err != nil || got == count {
		t.Fatal("no news for a new mail", got, err)
	}
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
	if wait := time.Since(start); wait > 3*time.Second {
		t.Fatal("too slow", wait)
	}
	watcher.Unwatch()
	if len(watcher.watch.open) != 0 {
		t.Fatal("the watch did not end")
	}
}
