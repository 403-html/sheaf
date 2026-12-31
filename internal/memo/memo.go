// Package memo keeps the results of slow pure functions.
package memo

import "sync"

const most = 200_000 // entries, then the memory is free again

// Of returns f with a memory. The result must depend only on the key.
func Of[V any](f func(string) V) func(string) V {
	var mu sync.RWMutex
	known := map[string]V{}
	return func(key string) V {
		mu.RLock()
		v, ok := known[key]
		mu.RUnlock()
		if ok {
			return v
		}
		v = f(key)
		mu.Lock()
		if len(known) >= most {
			clear(known)
		}
		known[key] = v
		mu.Unlock()
		return v
	}
}
