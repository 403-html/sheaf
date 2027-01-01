package moves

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

func (m *Moves) CountLog(request OldLog) (store.LogInfo, error) {
	before, err := request.until()
	if err != nil {
		return store.LogInfo{}, err
	}
	return m.Store.CountLog(request.Account, before)
}

// CleanLog removes entries of the undo log. No mail moves.
func (m *Moves) CleanLog(request OldLog) (store.LogInfo, error) {
	defer m.Begin()()
	before, err := request.until()
	if err != nil {
		return store.LogInfo{}, err
	}
	return m.Store.CleanLog(request.Account, before)
}
