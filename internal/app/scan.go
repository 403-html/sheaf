package app

import (
	"errors"

	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/store"
)

// scanRun is a scan in progress. More than one page can wait for it.
type scanRun struct {
	done chan struct{}
	res  *core.Result
	err  error
}

// Scan starts a scan, or waits for the running one and returns its result.
func (a *App) Scan() (*core.Result, error) {
	a.scanMu.Lock()
	if run := a.running; run != nil {
		a.scanMu.Unlock()
		<-run.done
		return run.res, run.err
	}
	if !a.Working.TryLock() {
		a.scanMu.Unlock()
		return nil, ErrBusy
	}
	latest := &scanRun{done: make(chan struct{}), err: errors.New("The scan stopped")}
	a.running = latest
	a.scanMu.Unlock()
	defer func() {
		a.scanMu.Lock()
		a.running = nil
		a.End()
		a.scanMu.Unlock()
		close(latest.done)
	}()
	go a.RefreshSites()
	latest.res, latest.err = a.scan()
	return latest.res, latest.err
}

// scan reads new headers from all accounts, then applies approved rules.
func (a *App) scan() (*core.Result, error) {
	if err := a.TidyRules(); err != nil {
		return nil, err
	}
	accounts, err := a.Store.Accounts()
	if err != nil {
		return nil, err
	}
	res := &core.Result{Errors: []string{}}
	fail := func(account store.Account, err error) {
		msg := ""
		if err != nil {
			msg = err.Error()
			res.Errors = append(res.Errors, account.Name+": "+msg)
		}
		if err := a.Store.ScanResult(account.ID, msg); err != nil {
			res.Errors = append(res.Errors, err.Error())
		}
	}
	var good []store.Account
	for _, account := range accounts {
		added, err := a.Sync(account)
		res.New += added
		fail(account, err)
		if err == nil {
			good = append(good, account)
		}
	}
	// Folder rules run first, so an archive rule does not take the same mail.
	// Rules run after every account is read, so that all senders are known.
	rows, _, _, err := a.Rows()
	if err != nil {
		return res, err
	}
	sweeps, err := a.Store.Sweeps()
	if err != nil {
		return res, err
	}
	for _, account := range good {
		err := a.RunRules(res, account, rows)
		if err == nil {
			var added int
			added, err = a.RunSweeps(account, rows, sweeps, true)
			res.Deleted += added
		}
		if err == nil {
			err = a.FileNew(account, res)
		}
		if err == nil {
			err = a.SaveKept(account)
		}
		if err != nil {
			fail(account, err)
		}
	}
	return res, a.Store.Tidy()
}
