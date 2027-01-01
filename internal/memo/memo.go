// Package memo keeps the results of slow pure functions.
package memo

import "sync"

const most = 200_000 // entries, then the memory is free again

// Of returns f with a memory. The result must depend only on the key.
func Of[V any](work func(string) V) func(string) V {
	var lock sync.RWMutex
	known := map[string]V{}
	return func(key string) V {
		lock.RLock()
		value, ok := known[key]
		lock.RUnlock()
		if ok {
			return value
		}
		value = work(key)
		lock.Lock()
		if len(known) >= most {
			clear(known)
		}
		known[key] = value
		lock.Unlock()
		return value
	}
}
