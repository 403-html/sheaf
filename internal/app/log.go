package app

import (
	"errors"
	"time"

	"github.com/403-html/sheaf/internal/store"
)

// OldLog is the part of the undo log that the user wants to remove. 0 days is all of it.
type OldLog struct {
	Account int64
	Days    int
}

func (q OldLog) until() (int64, error) {
	if q.Days < 0 {
		return 0, errors.New("the number of days is wrong")
	}
	return time.Now().AddDate(0, 0, -q.Days).Unix(), nil
}

func (a *App) CountLog(q OldLog) (store.LogInfo, error) {
	at, err := q.until()
	if err != nil {
		return store.LogInfo{}, err
	}
	return a.st.CountLog(q.Account, at)
}

// CleanLog removes entries of the undo log. No mail moves.
func (a *App) CleanLog(q OldLog) (store.LogInfo, error) {
	defer a.begin()()
	at, err := q.until()
	if err != nil {
		return store.LogInfo{}, err
	}
	return a.st.CleanLog(q.Account, at)
}
