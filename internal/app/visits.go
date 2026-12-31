package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/403-html/sheaf/internal/store"
)

// ---- mail that came since the last visit of a group ----

// visit is the newest mail and the time when the user last opened a group.
type visit struct {
	ID int64 `json:"id"`
	At int64 `json:"at"`
}

const (
	visitsPref = "visits"
	visitsBase = "base@%d" // of one account, for a group that the user did not open yet
	lateBy     = 24 * 3600
)

var placeName = regexp.MustCompile(`^([1-6]|2/[A-Za-z0-9]{1,20})@\d+$`)

func place(r *Row, account int64) string {
	if r.Group == Protected && len(r.Reasons) > 0 {
		return fmt.Sprintf("%d/%s@%d", r.Group, r.Reasons[0], account)
	}
	return fmt.Sprintf("%d@%d", r.Group, account)
}

func newest(rows []*Row) (id int64) {
	for _, r := range rows {
		if r.Group == Spam {
			continue // it has its own numbers
		}
		for _, m := range r.msgs {
			id = max(id, m.ID)
		}
	}
	return id
}

func (a *App) visits() (map[string]visit, error) {
	prefs, err := a.st.Prefs()
	v := map[string]visit{}
	if err == nil && prefs[visitsPref] != "" {
		err = json.Unmarshal([]byte(prefs[visitsPref]), &v)
	}
	return v, err
}

func (a *App) saveVisits(v map[string]visit) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return a.st.SetPref(visitsPref, string(b))
}

// fresh counts the unread mails of each row that came after the last visit.
// Old mail that only changed its place, for example after undo, does not count.
func (a *App) fresh(rows []*Row, accounts []store.Account) (out map[string]map[int64]int, since map[string]map[int64]int64, err error) {
	a.visitMu.Lock()
	defer a.visitMu.Unlock()
	v, err := a.visits()
	if err != nil {
		return nil, nil, err
	}
	// The first import of an account is not new mail, so it sets the start.
	base, added := map[int64]visit{}, false
	for _, ac := range accounts {
		key := fmt.Sprintf(visitsBase, ac.ID)
		b, ok := v[key]
		if !ok && ac.LastScan > 0 {
			b, ok, added = visit{newest(rows), time.Now().Unix()}, true, true
			v[key] = b
		}
		if ok {
			base[ac.ID] = b
		}
	}
	if added {
		if err := a.saveVisits(v); err != nil {
			return nil, nil, err
		}
	}
	out, since = map[string]map[int64]int{}, map[string]map[int64]int64{}
	for _, r := range rows {
		if r.Group == Spam || r.Mine {
			continue
		}
		for _, m := range r.msgs {
			last, ok := v[place(r, m.Account)]
			if !ok {
				last, ok = base[m.Account]
			}
			if !ok || m.Seen || m.ID <= last.ID || m.Date < last.At-lateBy {
				continue
			}
			if out[r.Key] == nil {
				out[r.Key], since[r.Key] = map[int64]int{}, map[int64]int64{}
			}
			out[r.Key][m.Account]++
			since[r.Key][m.Account] = last.ID
		}
	}
	return out, since, nil
}

// Visit saves that the user saw these groups, up to the newest mail of the page.
func (a *App) Visit(places []string, id int64) error {
	a.visitMu.Lock()
	defer a.visitMu.Unlock()
	v, err := a.visits()
	if err != nil {
		return err
	}
	if len(places) > 500 {
		return errors.New("Unknown group")
	}
	for _, p := range places {
		if !placeName.MatchString(p) {
			return errors.New("Unknown group")
		}
		if id >= v[p].ID {
			v[p] = visit{id, time.Now().Unix()}
		}
	}
	return a.saveVisits(v)
}
