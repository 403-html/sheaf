package core

import (
	"errors"
	"sync"
	"time"

	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

// idle is how long an unused connection stays open. Some servers refuse many logins in a row.
const idle = 2 * time.Minute

// pool keeps one connection for each account. Only the owner of op uses it.
type pool struct {
	open  map[int64]*mailbox.Session
	timer *time.Timer
}

func (c *Core) HangUp() {
	for id, session := range c.pool.open {
		session.Close()
		delete(c.pool.open, id)
	}
}

// Lease returns the open connection of an account, or a new one. Call release after use.
func (c *Core) Lease(account store.Account) (session *mailbox.Session, release func(), err error) {
	pool := &c.pool
	if session = pool.open[account.ID]; session != nil && !session.Alive() {
		session.Close()
		delete(pool.open, account.ID)
		session = nil
	}
	if session == nil {
		if session, err = c.open(account); err != nil {
			return nil, nil, err
		}
		if pool.open == nil {
			pool.open = map[int64]*mailbox.Session{}
			pool.timer = time.AfterFunc(idle, c.rest)
		}
		pool.open[account.ID] = session
	}
	return session, func() { pool.timer.Reset(idle) }, nil
}

// rest closes the connections that nobody used for a while.
func (c *Core) rest() {
	if !c.Working.TryLock() {
		return // the running task starts the wait again
	}
	defer c.Working.Unlock()
	c.HangUp()
}

// reader keeps one connection per account, so mails open fast.
// A session closes itself when it is idle.
type reader struct {
	Mu     sync.Mutex
	open   map[int64]*mailbox.Session
	cache  sync.Mutex // for the bodies, so a loaded mail never waits for the server
	bodies map[int64]*mailbox.Body
	order  []int64
}

func (r *reader) Close(acct int64) {
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if session := r.open[acct]; session != nil {
		session.Close()
		delete(r.open, acct)
	}
	r.cache.Lock()
	defer r.cache.Unlock()
	r.bodies, r.order = nil, nil
}

func (r *reader) cached(id int64) *mailbox.Body {
	r.cache.Lock()
	defer r.cache.Unlock()
	return r.bodies[id]
}

// Use runs f and connects again once if the old connection is dead.
func (c *Core) Use(acct int64, work func(*mailbox.Session) error) error {
	return c.UseOf(&c.Reader, acct, work)
}

func (c *Core) UseOf(source *reader, acct int64, work func(*mailbox.Session) error) error {
	for {
		session := source.open[acct]
		fresh := session == nil
		if fresh {
			account, err := c.Account(acct)
			if err != nil {
				return err
			}
			if session, err = c.open(account); err != nil {
				return err
			}
			if source.open == nil {
				source.open = map[int64]*mailbox.Session{}
			}
			source.open[acct] = session
		}
		err := work(session)
		if err == nil || errors.Is(err, mailbox.ErrGone) {
			return err
		}
		session.Close()
		delete(source.open, acct)
		if fresh {
			return err
		}
	}
}
