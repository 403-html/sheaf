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
	w := &a.watch
	w.mu.Lock()
	a.watchAll(accounts)
	n, news := w.n, w.news
	w.mu.Unlock()
	if since < 0 || n != since {
		return n, nil
	}
	late := time.NewTimer(newsWait)
	defer late.Stop()
	select {
	case <-news:
	case <-late.C:
	case <-ctx.Done():
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.n, nil
}

// watchAll starts what is missing. The caller holds the lock.
func (a *App) watchAll(accounts []store.Account) {
	w := &a.watch
	if w.open == nil {
		w.open, w.news = map[int64]context.CancelFunc{}, make(chan struct{})
		w.timer = time.AfterFunc(watchLeft, a.unwatch)
	}
	w.timer.Reset(watchLeft)
	for i, ac := range accounts {
		if w.open[ac.ID] == nil {
			ctx, stop := context.WithCancel(context.Background())
			w.open[ac.ID] = stop
			go a.watchOne(ctx, ac, watchFirst+time.Duration(i)*watchFirst/4)
		}
	}
}

func (a *App) unwatch() {
	a.watch.mu.Lock()
	defer a.watch.mu.Unlock()
	for id := range a.watch.open {
		a.unwatchOne(id)
	}
}

// unwatchOne needs the lock.
func (a *App) unwatchOne(id int64) {
	if stop := a.watch.open[id]; stop != nil {
		stop()
		delete(a.watch.open, id)
	}
}

// Tell makes the page read the state again.
func (a *App) Tell() { a.tell() }

func (a *App) tell() {
	w := &a.watch
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.news == nil { // no page asked yet
		return
	}
	w.n++
	close(w.news)
	w.news = make(chan struct{})
}

// watchOne connects again after a break, each time with a longer pause.
func (a *App) watchOne(ctx context.Context, ac store.Account, wait time.Duration) {
	for try := 0; ; {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		start := time.Now()
		err := a.watchInbox(ctx, ac)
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

func (a *App) watchInbox(ctx context.Context, ac store.Account) error {
	pw, err := a.secrets.Get(secretKey(ac))
	if err != nil {
		return err
	}
	cfg := a.config(ac, pw)
	cfg.OnMail = func() { go a.tell() }
	s, err := mailbox.Open(cfg)
	if err != nil {
		return err
	}
	defer s.Close()
	return s.Watch(ctx.Done())
}
