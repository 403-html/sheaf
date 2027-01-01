package news

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/store"
)

// visit is the newest mail and the time when the user last opened a group.
type visit struct {
	ID int64 `json:"id"`
	At int64 `json:"at"`
}

const (
	VisitsPref = "visits"
	visitsBase = "base@%d" // of one account, for a group that the user did not open yet
	lateBy     = 24 * 3600
)

var placeName = regexp.MustCompile(`^([1-6]|2/[A-Za-z0-9]{1,20})@\d+$`)

func place(row *groups.Row, account int64) string {
	if row.Group == groups.Protected && len(row.Reasons) > 0 {
		return fmt.Sprintf("%d/%s@%d", row.Group, row.Reasons[0], account)
	}
	return fmt.Sprintf("%d@%d", row.Group, account)
}

func Newest(rows []*groups.Row) (id int64) {
	for _, row := range rows {
		if row.Group == groups.Spam {
			continue // it has its own numbers
		}
		for _, msg := range row.Msgs {
			id = max(id, msg.ID)
		}
	}
	return id
}

func (w *Watcher) visits() (map[string]visit, error) {
	prefs, err := w.Store.Prefs()
	visits := map[string]visit{}
	if err == nil && prefs[VisitsPref] != "" {
		err = json.Unmarshal([]byte(prefs[VisitsPref]), &visits)
	}
	return visits, err
}

func (w *Watcher) saveVisits(visits map[string]visit) error {
	data, err := json.Marshal(visits)
	if err != nil {
		return err
	}
	return w.Store.SetPref(VisitsPref, string(data))
}

// FreshMails counts the unread mails of each row that came after the last visit.
// Old mail that only changed its place, for example after undo, does not count.
func (w *Watcher) FreshMails(rows []*groups.Row, accounts []store.Account) (out map[string]map[int64]int, since map[string]map[int64]int64, err error) {
	w.visitMu.Lock()
	defer w.visitMu.Unlock()
	visits, err := w.visits()
	if err != nil {
		return nil, nil, err
	}
	base, err := w.firstVisits(visits, rows, accounts)
	if err != nil {
		return nil, nil, err
	}
	out, since = map[string]map[int64]int{}, map[string]map[int64]int64{}
	for _, row := range rows {
		if row.Group == groups.Spam || row.Mine {
			continue
		}
		for _, msg := range row.Msgs {
			last, ok := visits[place(row, msg.Account)]
			if !ok {
				last, ok = base[msg.Account]
			}
			if !ok || msg.Seen || msg.ID <= last.ID || msg.Date < last.At-lateBy {
				continue
			}
			if out[row.Key] == nil {
				out[row.Key], since[row.Key] = map[int64]int{}, map[int64]int64{}
			}
			out[row.Key][msg.Account]++
			since[row.Key][msg.Account] = last.ID
		}
	}
	return out, since, nil
}

// firstVisits is the start of each account. The first import is not new mail, so it sets the start.
func (w *Watcher) firstVisits(visits map[string]visit, rows []*groups.Row, accounts []store.Account) (map[int64]visit, error) {
	base, hasNew := map[int64]visit{}, false
	for _, account := range accounts {
		key := fmt.Sprintf(visitsBase, account.ID)
		last, ok := visits[key]
		if !ok && account.LastScan > 0 {
			last, ok, hasNew = visit{Newest(rows), time.Now().Unix()}, true, true
			visits[key] = last
		}
		if ok {
			base[account.ID] = last
		}
	}
	if !hasNew {
		return base, nil
	}
	return base, w.saveVisits(visits)
}

// Visit saves that the user saw these groups, up to the newest mail of the page.
func (w *Watcher) Visit(places []string, id int64) error {
	w.visitMu.Lock()
	defer w.visitMu.Unlock()
	visits, err := w.visits()
	if err != nil {
		return err
	}
	if len(places) > core.MaxSteps {
		return errors.New("Unknown group")
	}
	for _, place := range places {
		if !placeName.MatchString(place) {
			return errors.New("Unknown group")
		}
		if id >= visits[place].ID {
			visits[place] = visit{id, time.Now().Unix()}
		}
	}
	return w.saveVisits(visits)
}
