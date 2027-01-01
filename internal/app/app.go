package app

// Close waits for the running task, then closes the connections and the database.
func (a *App) Close() error {
	a.Flush()
	a.Unwatch()
	a.Working.Lock()
	defer a.Working.Unlock()
	a.HangUp()
	a.Reader.CloseAll()
	a.Threads.CloseAll()
	return a.Store.Close()
}
