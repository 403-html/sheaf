package app

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"github.com/403-html/sheaf/internal/mailbox"
)

// ---- search: exact matches first, then similar words ----

const (
	nearMin  = 3 // shorter words match too much
	nearShow = 5 // with fewer exact results, similar mails show too
)

// text is what the search sees of a mail. All of it is folded: no case, no accents.
type text struct {
	fields []string // name, address and subject
	all    string
	words  []string
}

func textOf(name, addr, real, subject, folder string) text {
	t := text{fields: []string{fold(name), fold(addr), fold(real), fold(subject)}}
	t.all = strings.Join(append(slices.Clone(t.fields), fold(folder)), " ")
	t.words = strings.FieldsFunc(t.all, func(r rune) bool { return !letter(r) })
	return t
}

func letter(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// wanted is the text that the user typed.
type wanted struct {
	full  string
	words []string
	seen  map[string]int // cost of each word of the mails, so it is counted one time
}

func want(query string) *wanted {
	w := strings.Fields(fold(query))
	return &wanted{full: strings.Join(w, " "), words: w, seen: map[string]int{}}
}

// edges tells if a word starts before s[i:j], and if one ends after it. It takes the best place.
func edges(s, part string) (start, whole bool) {
	for at := 0; ; {
		i := strings.Index(s[at:], part)
		if i < 0 {
			return
		}
		i += at
		j := i + len(part)
		before, after := []rune(s[:i]), []rune(s[j:])
		if len(before) == 0 || !letter(before[len(before)-1]) {
			start = true
			if len(after) == 0 || !letter(after[0]) {
				return true, true
			}
		}
		at = j
	}
}

// rank gives 0 for the best match, and -1 if a word is not in the mail.
// The sender comes before the subject, and both come before the folder.
func (w *wanted) rank(t text) int {
	for _, x := range w.words {
		if !strings.Contains(t.all, x) {
			return -1
		}
	}
	best := 10 // a word is only in the folder name
	fields := strings.Join(t.fields, " ")
	if spread(fields, w.words, false) {
		best = 9
	}
	if spread(fields, w.words, true) {
		best = 8
	}
	for i, f := range t.fields {
		if !strings.Contains(f, w.full) {
			continue
		}
		title := 0
		if i == len(t.fields)-1 {
			title = 1
		}
		start, whole := edges(f, w.full)
		switch {
		case f == w.full:
			best = min(best, 3*title)
		case whole:
			best = min(best, 3*title+1)
		case start:
			best = min(best, 3*title+2)
		default:
			best = min(best, 6+title)
		}
	}
	return best
}

// spread tells if all words are in s, in any order. With starts, a word must begin there.
func spread(s string, words []string, starts bool) bool {
	for _, x := range words {
		if !strings.Contains(s, x) {
			return false
		}
		if start, _ := edges(s, x); starts && !start {
			return false
		}
	}
	return true
}

// near gives the cost of a mail with similar words, and -1 if a word has none.
// The words that matched go to lit, so the page can mark them.
func (w *wanted) near(t text, lit map[string]bool) int {
	sum, marks := 0, []string{}
	for _, x := range w.words {
		best, mark := -1, ""
		take := func(cost int, word string) {
			if cost >= 0 && (best < 0 || cost < best) {
				best, mark = cost, word
			}
		}
		if strings.Contains(t.all, x) {
			take(0, x)
		}
		for i := 0; i < len(t.words) && best != 0; i++ {
			take(w.like(x, t.words[i]), t.words[i])
			if i > 0 && joined(x, t.words[i-1], t.words[i]) {
				take(4, t.words[i-1]+" "+t.words[i])
			}
		}
		if best < 0 {
			return -1
		}
		sum += best
		marks = append(marks, strings.Fields(mark)...)
	}
	for _, m := range marks {
		lit[m] = true
	}
	return sum
}

func (w *wanted) like(x, word string) int {
	key := x + " " + word
	c, ok := w.seen[key]
	if !ok {
		c = like([]rune(x), []rune(word))
		w.seen[key] = c
	}
	return c
}

// like compares one typed word with one word of a mail. Wrong, extra or swapped letters cost
// the least. Then come words with all typed letters in the same order.
func like(x, word []rune) int {
	if len(x) < nearMin || len(word) < nearMin {
		return -1
	}
	limit := 0
	if len(x) >= 4 {
		limit = 1 + len(x)/8
	}
	best := limit + 1
	for n := max(1, len(x)-limit); n <= min(len(word), len(x)+limit) && limit > 0; n++ {
		if d := typos(x, word[:n]); d < best {
			best = d
		}
	}
	if best <= limit {
		return best
	}
	if x[0] != word[0] || len(word) > 2*len(x) {
		return -1
	}
	i := 0
	for _, r := range word {
		if i < len(x) && x[i] == r {
			i++
		}
	}
	if i < len(x) {
		return -1
	}
	return 3 + len(word) - len(x)
}

// joined reports a typed word made of the starts of two words: "gitact" for "GitHub Actions".
func joined(x, a, b string) bool {
	for i := 2; i <= len(x)-2; i++ {
		if strings.HasPrefix(a, x[:i]) && strings.HasPrefix(b, x[i:]) {
			return true
		}
	}
	return false
}

// typos counts the letters to change, add, remove or swap.
func typos(a, b []rune) int {
	var old, prev []int
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		old, prev, row = prev, row, make([]int, len(b)+1)
		row[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			row[j] = min(prev[j]+1, row[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				row[j] = min(row[j], old[j-2]+1)
			}
		}
	}
	return row[len(b)]
}

// Inside finds mails by their text, then by their headers. Only the mail server has these.
// Mails that List finds are not in the result.
func (a *App) Inside(ctx context.Context, f Filter) (*Page, error) {
	p := &Page{Items: []*Item{}}
	w := want(f.Query)
	if len(w.full) < nearMin {
		return p, nil
	}
	ix, err := a.indexed()
	if err != nil {
		return nil, err
	}
	type place struct {
		acct   int64
		folder string
	}
	type uid struct{ validity, uid uint32 }
	places, order := map[place]map[uid]*Item{}, []place{}
	for _, it := range ix.items {
		if it.Group == Spam || !f.fits(it) || w.rank(it.text) >= 0 {
			continue
		}
		at := place{it.Account, folderOf(it)}
		if places[at] == nil {
			places[at] = map[uid]*Item{}
			order = append(order, at)
		}
		places[at][uid{it.msg.UIDValidity, it.msg.UID}] = it
	}
	hits := map[string][]*Item{}
	for _, at := range order {
		var validity uint32
		var body, head []uint32
		err := a.threadUse(ctx, at.acct, func(s *mailbox.Session) (err error) {
			validity, body, head, err = s.Contents(at.folder, strings.Fields(f.Query))
			return
		})
		if ctx.Err() != nil {
			return nil, ctx.Err() // the user typed something else
		}
		if err != nil {
			ac, _ := a.account(at.acct)
			p.Errors = append(p.Errors, ac.Name+": "+err.Error())
			continue
		}
		// A word that most mails have in their headers, such as your address, tells nothing.
		if len(head) > 20 && len(head)*4 > len(places[at]) {
			head = nil
		}
		for hit, uids := range map[string][]uint32{"text": body, "head": head} {
			for _, u := range uids {
				if it := places[at][uid{validity, u}]; it != nil {
					c := *it
					c.Hit = hit
					hits[hit] = append(hits[hit], &c)
				}
			}
		}
	}
	for _, k := range []string{"text", "head"} {
		p.Items = append(p.Items, sorted(hits[k], Filter{})...)
	}
	p.Total = len(p.Items)
	return p, nil
}
