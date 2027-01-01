// Package core is what all features share: the database, the connections, the lists and the lock.
package core

import (
	"sync"
	"sync/atomic"

	"github.com/403-html/sheaf/internal/store"
)

// Core belongs to one App. Each feature holds the same one.
type Core struct {
	Store    *store.Store
	Secrets  Secrets
	Insecure bool       // demo and tests only
	Working  sync.Mutex // one task at a time changes mail
	Rev      atomic.Int64
	Reader   reader
	Threads  reader // its own connections: a search in a big folder can take minutes
	Lists    indexCache
	Live     live
	progress atomic.Value
	batch    *batch // only while a batch runs, under Working
	pool     pool
}

func New(storage *store.Store, secrets Secrets, insecure bool) *Core {
	shared := &Core{Store: storage, Secrets: secrets, Insecure: insecure}
	shared.progress.Store("")
	shared.Rev.Store(1)
	return shared
}
