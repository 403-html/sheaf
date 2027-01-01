package search

import (
	"context"
	"strings"

	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
)

const (
	inTitle     = 1 // a hit in the subject is worse than one in the sender
	byWhole     = 1 // the query is some whole words of the field
	byStart     = 2 // the query starts a word
	rankStep    = 3
	inWord      = 2 * rankStep // the query is only inside of a word
	byJoined    = 4            // the cost if the user wrote two words as one
	typoFrom    = 4            // letters, a shorter word must be right
	typoStep    = 8            // one more mistake for so many letters
	nearMin     = 3            // shorter words match too much
	nearShow    = 5            // with fewer exact results, similar mails show too
	commonHead  = 20
	commonShare = 4
)

// wanted is the text that the user typed.
type wanted struct {
	full  string
	words []string
	seen  map[string]int // cost of each word of the mails, so it is counted one time
}

func want(query string) *wanted {
	words := strings.Fields(core.Fold(query))
	return &wanted{full: strings.Join(words, " "), words: words, seen: map[string]int{}}
}

// edges tells if a word starts before s[i:j], and if one ends after it. It takes the best place.
func edges(text, part string) (start, whole bool) {
	for from := 0; ; {
		i := strings.Index(text[from:], part)
		if i < 0 {
			return
		}
		i += from
		end := i + len(part)
		before, after := []rune(text[:i]), []rune(text[end:])
		if len(before) == 0 || !core.Letter(before[len(before)-1]) {
			start = true
			if len(after) == 0 || !core.Letter(after[0]) {
				return true, true
			}
		}
		from = end
	}
}

// rank gives 0 for the best match, and -1 if a word is not in the mail.
// The sender comes before the subject, and both come before the folder.
func (w *wanted) rank(words core.Text) int {
	for _, word := range w.words {
		if !strings.Contains(words.All, word) {
			return -1
		}
	}
	best := 10 // a word is only in the folder name
	fields := strings.Join(words.Fields, " ")
	if spread(fields, w.words, false) {
		best = 9
	}
	if spread(fields, w.words, true) {
		best = 8
	}
	for i, field := range words.Fields {
		if !strings.Contains(field, w.full) {
			continue
		}
		title := 0
		if i == len(words.Fields)-1 {
			title = inTitle
		}
		start, whole := edges(field, w.full)
		switch {
		case field == w.full:
			best = min(best, rankStep*title)
		case whole:
			best = min(best, rankStep*title+byWhole)
		case start:
			best = min(best, rankStep*title+byStart)
		default:
			best = min(best, inWord+title)
		}
	}
	return best
}

// spread tells if all words are in s, in any order. With starts, a word must begin there.
func spread(text string, words []string, starts bool) bool {
	for _, word := range words {
		if !strings.Contains(text, word) {
			return false
		}
		if start, _ := edges(text, word); starts && !start {
			return false
		}
	}
	return true
}

// near gives the cost of a mail with similar words, and -1 if a word has none.
// The words that matched go to lit, so the page can mark them.
func (w *wanted) near(words core.Text, lit map[string]bool) int {
	sum, marks := 0, []string{}
	for _, part := range w.words {
		best, mark := -1, ""
		take := func(cost int, word string) {
			if cost >= 0 && (best < 0 || cost < best) {
				best, mark = cost, word
			}
		}
		if strings.Contains(words.All, part) {
			take(0, part)
		}
		for i := 0; i < len(words.Words) && best != 0; i++ {
			take(w.like(part, words.Words[i]), words.Words[i])
			if i > 0 && joined(part, words.Words[i-1], words.Words[i]) {
				take(byJoined, words.Words[i-1]+" "+words.Words[i])
			}
		}
		if best < 0 {
			return -1
		}
		sum += best
		marks = append(marks, strings.Fields(mark)...)
	}
	for _, mark := range marks {
		lit[mark] = true
	}
	return sum
}

func (w *wanted) like(typed, word string) int {
	key := typed + " " + word
	best, ok := w.seen[key]
	if !ok {
		best = like([]rune(typed), []rune(word))
		w.seen[key] = best
	}
	return best
}

// like compares one typed word with one word of a mail. Wrong, extra or swapped letters cost
// the least. Then come words with all typed letters in the same order.
func like(typed, word []rune) int {
	if len(typed) < nearMin || len(word) < nearMin {
		return -1
	}
	limit := 0
	if len(typed) >= typoFrom {
		limit = 1 + len(typed)/typoStep
	}
	best := limit + 1
	for length := max(1, len(typed)-limit); length <= min(len(word), len(typed)+limit) && limit > 0; length++ {
		if distance := typos(typed, word[:length]); distance < best {
			best = distance
		}
	}
	if best <= limit {
		return best
	}
	if typed[0] != word[0] || len(word) > 2*len(typed) {
		return -1
	}
	i := 0
	for _, char := range word {
		if i < len(typed) && typed[i] == char {
			i++
		}
	}
	if i < len(typed) {
		return -1
	}
	return 3 + len(word) - len(typed)
}

// joined reports a typed word made of the starts of two words: "gitact" for "GitHub Actions".
func joined(whole, first, second string) bool {
	for i := 2; i <= len(whole)-2; i++ {
		if strings.HasPrefix(first, whole[:i]) && strings.HasPrefix(second, whole[i:]) {
			return true
		}
	}
	return false
}

// typos counts the letters to change, add, remove or swap.
func typos(first, second []rune) int {
	var old, prev []int
	row := make([]int, len(second)+1)
	for column := range row {
		row[column] = column
	}
	for i := 1; i <= len(first); i++ {
		old, prev, row = prev, row, make([]int, len(second)+1)
		row[0] = i
		for column := 1; column <= len(second); column++ {
			cost := 1
			if first[i-1] == second[column-1] {
				cost = 0
			}
			row[column] = min(prev[column]+1, row[column-1]+1, prev[column-1]+cost)
			if i > 1 && column > 1 && first[i-1] == second[column-2] && first[i-2] == second[column-1] {
				row[column] = min(row[column], old[column-2]+1)
			}
		}
	}
	return row[len(second)]
}

type (
	mailPlace struct {
		acct   int64
		folder string
	}
	serverID struct{ validity, uid uint32 }
)

// Inside finds mails by their text, then by their headers. Only the mail server has these.
// Mails that List finds are not in the result.
func (f *Finder) Inside(ctx context.Context, filter Filter) (*core.Page, error) {
	found := &core.Page{Items: []*core.Item{}}
	wanted := want(filter.Query)
	if len(wanted.full) < nearMin {
		return found, nil
	}
	index, err := f.Indexed()
	if err != nil {
		return nil, err
	}
	places, order := notFound(index, filter, wanted)
	var inText, inHead []*core.Item
	for _, place := range order {
		text, head, err := f.inFolder(ctx, place, strings.Fields(filter.Query), places[place])
		if ctx.Err() != nil {
			return nil, ctx.Err() // the user typed something else
		}
		if err != nil {
			account, _ := f.Account(place.acct)
			found.Errors = append(found.Errors, account.Name+": "+err.Error())
			continue
		}
		inText, inHead = append(inText, text...), append(inHead, head...)
	}
	found.Items = append(append(found.Items, sorted(inText, Filter{})...), sorted(inHead, Filter{})...)
	found.Total = len(found.Items)
	return found, nil
}

// notFound are the mails of a view that List does not find, and their folders in order.
func notFound(lists *core.Index, filter Filter, wanted *wanted) (places map[mailPlace]map[serverID]*core.Item, order []mailPlace) {
	places = map[mailPlace]map[serverID]*core.Item{}
	for _, item := range lists.Items {
		if item.Group == groups.Spam || !filter.fits(item) || wanted.rank(item.Text) >= 0 {
			continue
		}
		where := mailPlace{item.Account, core.FolderOf(item)}
		if places[where] == nil {
			places[where] = map[serverID]*core.Item{}
			order = append(order, where)
		}
		places[where][serverID{item.Msg.UIDValidity, item.Msg.UID}] = item
	}
	return places, order
}

// inFolder asks the server for mails with these words in the text and in the headers.
func (f *Finder) inFolder(ctx context.Context, place mailPlace, words []string, items map[serverID]*core.Item) (inText, inHead []*core.Item, err error) {
	var validity uint32
	var body, head []uint32
	if err := f.threadUse(ctx, place.acct, func(session *mailbox.Session) (err error) {
		validity, body, head, err = session.Contents(place.folder, words)
		return err
	}); err != nil {
		return nil, nil, err
	}
	// A word that most mails have in their headers, such as your address, tells nothing.
	if len(head) > commonHead && len(head)*commonShare > len(items) {
		head = nil
	}
	pick := func(hit string, uids []uint32) (out []*core.Item) {
		for _, uid := range uids {
			if item := items[serverID{validity, uid}]; item != nil {
				copied := *item
				copied.Hit = hit
				out = append(out, &copied)
			}
		}
		return out
	}
	return pick("text", body), pick("head", head), nil
}
