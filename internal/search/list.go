package search

import (
	"bytes"
	"cmp"
	"maps"
	"slices"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/pattern"
)

// Filter selects mails. Empty fields match everything.
type Filter struct {
	Account         int64
	Group           int
	Key             string
	Folder          string // one folder of the user
	Query           string
	Unread, Starred bool
	Offset, Limit   int
	Near            bool   // similar mails too, if there are few exact ones
	Sort            string // from, subject, or date. Empty puts the best match of a search first
	Asc             bool
}

// sorted returns the items in the order of the filter. The index is newest first.
func sorted(items []*core.Item, filter Filter) []*core.Item {
	text := map[string]func(*core.Item) string{
		"from":    func(item *core.Item) string { return cmp.Or(item.Name, item.Addr) },
		"subject": func(item *core.Item) string { return pattern.Clean(item.Subject) },
	}[filter.Sort]
	if text == nil && !filter.Asc {
		return items
	}
	items = slices.Clone(items)
	if text == nil {
		slices.Reverse(items)
		return items
	}
	collator, buf := collate.New(language.Und, collate.IgnoreCase), collate.Buffer{}
	keys := make(map[*core.Item][]byte, len(items))
	for _, item := range items {
		keys[item] = collator.KeyFromString(&buf, text(item))
	}
	slices.SortStableFunc(items, func(item, next *core.Item) int {
		if filter.Asc {
			return bytes.Compare(keys[item], keys[next])
		}
		return bytes.Compare(keys[next], keys[item])
	})
	return items
}

func (f *Finder) List(filter Filter) (*core.Page, error) {
	index, err := f.Indexed()
	if err != nil {
		return nil, err
	}
	wanted := want(filter.Query)
	items := slices.DeleteFunc(slices.Clone(sorted(index.Items, filter)), func(item *core.Item) bool { return !filter.fits(item) })
	found, others := exactHits(items, wanted, filter.Sort != "")
	page := &core.Page{Items: []*core.Item{}, Keys: map[string]int{}}
	var more []*core.Item
	if filter.Near && len(wanted.words) > 0 && (len(found) == 0 || filter.Offset == 0 && len(found) < nearShow) {
		more, page.Lit = nearHits(others, wanted)
	}
	if len(found) == 0 && len(more) > 0 {
		page.Near, found, more = true, more, nil
		if filter.Sort != "" {
			found = inOrderOf(items, found)
		}
	}
	page.Total = len(found)
	page.Items = append(page.Items, found[min(filter.Offset, len(found)):min(filter.Offset+filter.Limit, len(found))]...)
	page.Similar = more[:min(len(more), nearShow)]
	if len(wanted.words) > 0 {
		for i, item := range found {
			if page.Keys[item.Key] == 0 {
				page.Keys[item.Key] = i + 1
			}
		}
	}
	return page, nil
}

// exactHits are the mails with all words, the best first, and the mails without them.
func exactHits(items []*core.Item, wanted *wanted, keepOrder bool) (found, others []*core.Item) {
	byScore := map[int][]*core.Item{}
	for _, item := range items {
		score := 0
		if len(wanted.words) > 0 {
			score = wanted.rank(item.Text)
		}
		if score < 0 {
			others = append(others, item)
			continue
		}
		if keepOrder {
			score = 0 // the order of the user wins
		}
		byScore[score] = append(byScore[score], item)
	}
	return byRank(byScore), others
}

// nearHits are mails with similar words, and these words.
func nearHits(items []*core.Item, wanted *wanted) (found []*core.Item, words []string) {
	byScore, lit := map[int][]*core.Item{}, map[string]bool{}
	for _, item := range items {
		if score := wanted.near(item.Text, lit); score >= 0 {
			byScore[score] = append(byScore[score], item)
		}
	}
	return byRank(byScore), slices.Sorted(maps.Keys(lit))
}

func inOrderOf(items, some []*core.Item) []*core.Item {
	isIn := map[*core.Item]bool{}
	for _, item := range some {
		isIn[item] = true
	}
	return slices.DeleteFunc(slices.Clone(items), func(item *core.Item) bool { return !isIn[item] })
}

// byRank puts the lists in one list, the lowest number first.
func byRank(lists map[int][]*core.Item) (out []*core.Item) {
	for _, score := range slices.Sorted(maps.Keys(lists)) {
		out = append(out, lists[score]...)
	}
	return
}

// fits tells if a mail is in the view. The words of a search do not count here.
func (f Filter) fits(item *core.Item) bool {
	if item.Group == groups.Spam && f.Group != groups.Spam && f.Key != item.Key || f.Group != 0 && (item.Group != f.Group || strings.HasPrefix(item.Key, groups.SentKey)) {
		return false
	}
	isSame := func(wanted, value string) bool { return wanted == "" || wanted == value }
	return (f.Account == 0 || item.Account == f.Account) && isSame(f.Key, item.Key) && isSame(f.Folder, item.Folder) &&
		!(f.Unread && item.Seen) && !(f.Starred && !item.Flagged)
}
