package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

// watch keeps one waiting connection for each account while a page is open.
type watch struct {
	mu    sync.Mutex
	open  map[int64]context.CancelFunc
	timer *time.Timer
	n     int64
	news  chan struct{} // closed at the next news
}

var (
	watchFirst = 20 * time.Second // the first scan logs in at the start, so the watch waits
	watchPause = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute}
)

const (
	newsWait  = 50 * time.Second
	watchLeft = 2 * time.Minute // the watch ends this long after the last page
)

// News returns a number that changes when a server reports new mail.
// It waits while the number is the same as since. A negative since does not wait.
func (a *App) News(ctx context.Context, since int64) (int64, error) {
	accounts, err := a.st.Accounts()
	if err != nil {
		return 0, err
	}
	watcher := &a.watch
	watcher.mu.Lock()
	a.watchAll(accounts)
	count, news := watcher.n, watcher.news
	watcher.mu.Unlock()
	if since < 0 || count != since {
		return count, nil
	}
	late := time.NewTimer(newsWait)
	defer late.Stop()
	select {
	case <-news:
	case <-late.C:
	case <-ctx.Done():
	}
	watcher.mu.Lock()
	defer watcher.mu.Unlock()
	return watcher.n, nil
}

// watchAll starts what is missing. The caller holds the lock.
func (a *App) watchAll(accounts []store.Account) {
	watcher := &a.watch
	if watcher.open == nil {
		watcher.open, watcher.news = map[int64]context.CancelFunc{}, make(chan struct{})
		watcher.timer = time.AfterFunc(watchLeft, a.unwatch)
	}
	watcher.timer.Reset(watchLeft)
	for i, account := range accounts {
		if watcher.open[account.ID] == nil {
			ctx, stop := context.WithCancel(context.Background())
			watcher.open[account.ID] = stop
			go a.watchOne(ctx, account, watchFirst+time.Duration(i)*watchFirst/4)
		}
	}
}

func (a *App) unwatch() {
	a.watch.mu.Lock()
	defer a.watch.mu.Unlock()
	for _, stop := range a.watch.open {
		stop()
	}
	clear(a.watch.open)
}

func (a *App) unwatchOne(id int64) {
	a.watch.mu.Lock()
	defer a.watch.mu.Unlock()
	if stop := a.watch.open[id]; stop != nil {
		stop()
		delete(a.watch.open, id)
	}
}

// Tell makes the page read the state again.
func (a *App) Tell() { a.tell() }

func (a *App) tell() {
	watcher := &a.watch
	watcher.mu.Lock()
	defer watcher.mu.Unlock()
	if watcher.news == nil { // no page asked yet
		return
	}
	watcher.n++
	close(watcher.news)
	watcher.news = make(chan struct{})
}

// watchOne connects again after a break, each time with a longer pause.
func (a *App) watchOne(ctx context.Context, account store.Account, wait time.Duration) {
	for try := 0; ; {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		start := time.Now()
		err := a.watchInbox(ctx, account)
		if ctx.Err() != nil || errors.Is(err, mailbox.ErrNoWatch) {
			return
		}
		if time.Since(start) > 10*time.Minute {
			try = 0
			a.tell() // mail can come during the pause
		}
		wait = watchPause[min(try, len(watchPause)-1)]
		if errors.Is(err, mailbox.ErrLogin) {
			wait = watchPause[len(watchPause)-1] // too many wrong logins can lock an account
		}
		try++
	}
}

func (a *App) watchInbox(ctx context.Context, account store.Account) error {
	password, err := a.secrets.Get(secretKey(account))
	if err != nil {
		return err
	}
	cfg := a.config(account, password)
	cfg.OnMail = func() { go a.tell() }
	session, err := mailbox.Open(cfg)
	if err != nil {
		return err
	}
	defer session.Close()
	return session.Watch(ctx.Done())
}
