package news

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/403-html/sheaf/internal/core"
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

// Tests change these two.
var (
	newsWait  = 50 * time.Second
	longWatch = 10 * time.Minute // after this time, a break is no reason to wait longer
)

const (
	watchLeft = 2 * time.Minute // the watch ends this long after the last page
)

// News returns a number that changes when a server reports new mail.
// It waits while the number is the same as since. A negative since does not wait.
func (w *Watcher) News(ctx context.Context, since int64) (int64, error) {
	accounts, err := w.Store.Accounts()
	if err != nil {
		return 0, err
	}
	watcher := &w.watch
	watcher.mu.Lock()
	w.watchAll(accounts)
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
func (w *Watcher) watchAll(accounts []store.Account) {
	watcher := &w.watch
	if watcher.open == nil {
		watcher.open, watcher.news = map[int64]context.CancelFunc{}, make(chan struct{})
		watcher.timer = time.AfterFunc(watchLeft, w.Unwatch)
	}
	watcher.timer.Reset(watchLeft)
	for i, account := range accounts {
		if watcher.open[account.ID] == nil {
			ctx, stop := context.WithCancel(context.Background())
			watcher.open[account.ID] = stop
			go w.watchOne(ctx, account, watchFirst+time.Duration(i)*watchFirst/4)
		}
	}
}

func (w *Watcher) Unwatch() {
	w.watch.mu.Lock()
	defer w.watch.mu.Unlock()
	for _, stop := range w.watch.open {
		stop()
	}
	clear(w.watch.open)
}

func (w *Watcher) UnwatchOne(id int64) {
	w.watch.mu.Lock()
	defer w.watch.mu.Unlock()
	if stop := w.watch.open[id]; stop != nil {
		stop()
		delete(w.watch.open, id)
	}
}

// Tell makes the page read the state again.
func (w *Watcher) Tell() { w.tell() }

func (w *Watcher) tell() {
	watcher := &w.watch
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
func (w *Watcher) watchOne(ctx context.Context, account store.Account, wait time.Duration) {
	for try := 0; ; {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		start := time.Now()
		err := w.watchInbox(ctx, account)
		if ctx.Err() != nil || errors.Is(err, mailbox.ErrNoWatch) {
			return
		}
		if time.Since(start) > longWatch { //nomutant:conditionals-boundary no test hits this exact moment
			try = 0
			w.tell() // mail can come during the pause
		}
		wait = watchPause[min(try, len(watchPause)-1)]
		if errors.Is(err, mailbox.ErrLogin) {
			wait = watchPause[len(watchPause)-1] // too many wrong logins can lock an account
		}
		try++
	}
}

func (w *Watcher) watchInbox(ctx context.Context, account store.Account) error {
	password, err := w.Secrets.Get(core.SecretKey(account))
	if err != nil {
		return err
	}
	cfg := w.Config(account, password)
	cfg.OnMail = func() { go w.tell() }
	session, err := mailbox.Open(cfg)
	if err != nil {
		return err
	}
	defer session.Close()
	return session.Watch(ctx.Done())
}
