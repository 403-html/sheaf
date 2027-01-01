package moves

import (
	"testing"
	"time"
)

func TestOldLog(t *testing.T) {
	now := time.Now()
	for days, want := range map[int]time.Time{0: now, 30: now.AddDate(0, 0, -30)} {
		if got, err := (OldLog{Days: days}).until(); err != nil || got < want.Unix() || got > want.Unix()+5 {
			t.Error(days, got, err)
		}
	}
	// A time in the future would remove too much.
	if _, err := (OldLog{Days: -1}).until(); err == nil {
		t.Error("-1 days")
	}
}
