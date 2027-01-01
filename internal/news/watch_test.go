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

// setup starts a server with two accounts. The watch starts at once.
func setup(t *testing.T, keys core.Secrets) (*Watcher, *demo.Server) {
	t.Helper()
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
	watcher := &Watcher{Core: core.New(storage, keys, true)}
	t.Cleanup(watcher.Unwatch)
	return watcher, srv
}

func TestNews(t *testing.T) {
	watcher, srv := setup(t, secrets{})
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

type wrongSecrets struct{ secrets }

func (wrongSecrets) Get(string) (string, error) { return "wrong", nil }

type noSecrets struct{ secrets }

func (noSecrets) Get(string) (string, error) { return "", errors.New("no keyring") }

// The watch tries again after a break. After a wrong login it waits the longest time.
func TestWatchPauses(t *testing.T) {
	old := watchPause
	t.Cleanup(func() { watchPause = old })
	watchPause = []time.Duration{time.Millisecond, time.Hour}
	for name, test := range map[string]struct {
		keys core.Secrets
		want int
	}{"no keyring": {noSecrets{}, 2}, "a wrong password": {wrongSecrets{}, 1}} {
		tries := 0
		counted := &counter{test.keys, &tries}
		watcher, _ := setup(t, counted)
		accounts, err := watcher.Store.Accounts()
		if err != nil {
			t.Fatal(err)
		}
		ctx, stop := context.WithTimeout(context.Background(), 500*time.Millisecond)
		watcher.watchOne(ctx, accounts[0], 0)
		stop()
		if tries != test.want {
			t.Errorf("%s: %d tries, want %d", name, tries, test.want)
		}
	}
}

// counter counts how often the watch needs the password.
type counter struct {
	core.Secrets
	tries *int
}

func (c *counter) Get(key string) (string, error) {
	*c.tries++
	return c.Secrets.Get(key)
}

func TestTell(t *testing.T) {
	watcher, _ := setup(t, secrets{})
	watcher.Tell() // no page asked yet
	first, err := watcher.News(context.Background(), -1)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(50*time.Millisecond, watcher.Tell)
	if got, err := watcher.News(context.Background(), first); err != nil || got != first+1 {
		t.Error(got, err)
	}
	if got, err := watcher.News(context.Background(), first); err != nil || got != first+1 {
		t.Error("old news must not wait:", got, err)
	}
	watcher.UnwatchOne(1)
	watcher.UnwatchOne(99)
	if len(watcher.watch.open) != 1 {
		t.Error("only one watch ends:", len(watcher.watch.open))
	}
}

func TestBadVisits(t *testing.T) {
	watcher, _ := setup(t, secrets{})
	if err := watcher.Visit(make([]string, core.MaxSteps+1), 1); err == nil {
		t.Error("too many groups")
	}
	if err := watcher.Visit([]string{"<b>"}, 1); err == nil {
		t.Error("a bad name")
	}
}

// The page asks again after some time, also without news.
func TestNewsWaitEnds(t *testing.T) {
	old := newsWait
	newsWait = 20 * time.Millisecond
	t.Cleanup(func() { newsWait = old })
	watcher, _ := setup(t, secrets{})
	first, err := watcher.News(context.Background(), -1)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := watcher.News(context.Background(), first); err != nil || got != first {
		t.Error(got, err)
	}
}

// After a long watch, the next one starts soon, and the page looks for mail of the pause.
func TestLongWatchBreaks(t *testing.T) {
	oldLong, oldPause := longWatch, watchPause
	longWatch, watchPause = 0, []time.Duration{time.Millisecond, time.Hour}
	t.Cleanup(func() { longWatch, watchPause = oldLong, oldPause })
	tries := 0
	watcher, _ := setup(t, &counter{noSecrets{}, &tries})
	accounts, err := watcher.Store.Accounts()
	if err != nil {
		t.Fatal(err)
	}
	watcher.watch.news = make(chan struct{})
	ctx, stop := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer stop()
	watcher.watchOne(ctx, accounts[0], 0)
	if tries < 3 || watcher.watch.n < 3 {
		t.Error(tries, watcher.watch.n)
	}
}
