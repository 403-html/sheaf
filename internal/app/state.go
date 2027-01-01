package app

import (
	"cmp"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/403-html/sheaf/internal/compose"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/news"
	"github.com/403-html/sheaf/internal/rules"
	"github.com/403-html/sheaf/internal/search"
	"github.com/403-html/sheaf/internal/sites"
	"github.com/403-html/sheaf/internal/store"
)

// SetPref saves a choice of the page.
func (a *App) SetPref(name, value string) error {
	if !slices.Contains([]string{"intro", "sorts", "lang", "look", "order", "folders", "details", "kinds", "split", "cut", "place", "file", "recent", "keep", "frame", "update"}, name) && !signPref.MatchString(name) || len(value) > 2000 {
		return errors.New("Unknown setting")
	}
	return a.Store.SetPref(name, value)
}

// signPref is the signature of one account.
var signPref = regexp.MustCompile(`^sign:\d+$`)

// Left is a sender that the user unsubscribed from.
type Left struct {
	Kind   string `json:"kind"`
	Sender string `json:"sender"`
	At     int64  `json:"at"`
}

type State struct {
	Rev      int64                `json:"rev"`
	Accounts []store.Account      `json:"accounts"`
	Unsubs   int                  `json:"unsubs"`
	Rows     []*groups.Row        `json:"rows"`
	Rules    []store.Rule         `json:"rules"`
	Marks    []store.Mark         `json:"marks"`
	Sweeps   []store.Sweep        `json:"sweeps"`
	Left     []Left               `json:"left"`
	Builtins []rules.BuiltinRule  `json:"builtins"`
	Prefs    map[string]string    `json:"prefs"`
	Batches  []store.Batch        `json:"batches"`
	LogSize  map[int64]int64      `json:"logSize"` // bytes for each account
	Used     map[string]store.Use `json:"used"`
	Total    int                  `json:"total"`
	// Fresh counts the mails since the last visit, by row and account.
	Fresh map[string]map[int64]int `json:"fresh"`
	// Since is the newest mail of the last visit, for the rows in Fresh.
	Since  map[string]map[int64]int64 `json:"since"`
	Newest int64                      `json:"newest"`
	Sites  sites.Sites                `json:"sites"`
}

func (a *App) State() (*State, error) {
	rev := a.Rev.Load()
	index, err := a.Indexed()
	if err != nil {
		return nil, err
	}
	batches, batchesErr := a.Store.Batches()
	marks, marksErr := a.Store.Marks()
	unsubs, unsubsErr := a.Unsubscribable()
	policy, policyErr := a.Store.Policy()
	prefs, prefsErr := a.Store.Prefs()
	sweeps, sweepsErr := a.Store.Sweeps()
	gone, goneErr := a.Store.Unsubs()
	if err := errors.Join(batchesErr, marksErr, unsubsErr, policyErr, prefsErr, sweepsErr, goneErr); err != nil {
		return nil, err
	}
	fresh, since, err := a.FreshMails(index.Rows, index.Accounts)
	if err != nil {
		return nil, err
	}
	delete(prefs, news.VisitsPref)
	left := []Left{}
	for number, messageID := range gone {
		kind, sender, _ := strings.Cut(number, "\n")
		left = append(left, Left{kind, sender, messageID})
	}
	slices.SortFunc(left, func(first, second Left) int { return cmp.Compare(first.Sender+first.Kind, second.Sender+second.Kind) })
	acc := make([]store.Account, len(index.Accounts)) // the index is shared, so copy
	for i, account := range index.Accounts {
		acc[i] = compose.Sending(account)
	}
	return &State{rev, acc, len(unsubs), index.Rows, index.Rules, marks, sweeps, left, rules.Builtins(policy), prefs, batches, index.Size, index.Used, len(index.Items), fresh, since, news.Newest(index.Rows), a.SitesInfo()}, nil
}

// ReadAll marks all mails of a view as read. It returns their ids for undo.
func (a *App) ReadAll(filter search.Filter) ([]int64, error) {
	filter.Unread, filter.Offset, filter.Limit = true, 0, math.MaxInt32
	found, err := a.List(filter)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for _, item := range found.Items {
		if item.Group != groups.Spam {
			ids = append(ids, item.ID)
		}
	}
	if len(ids) == 0 {
		return ids, nil
	}
	return ids, a.SetFlag(ids, true, true)
}
