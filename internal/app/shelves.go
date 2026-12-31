package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"log"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

// ---- groups become folders ----

// Shelf is one protected group of one account, and the folders where its mail is now.
type Shelf struct {
	Account int64          `json:"account"`
	Group   string         `json:"group"`  // "" is all mail that is in no protected group
	Places  map[string]int `json:"places"` // mails for each folder, "" is the inbox
}

// Shelving is the order of the user: this group goes to this folder.
type Shelving struct {
	Account       int64
	Group, Folder string
}

// These folders belong to the provider, so they always stay.
var byProvider = regexp.MustCompile(`(?i)^(\[Gmail\]|\[Google Mail\])(/|$)|spam|junk|unbekannt`)

// ownMail is the group of mail that the user wrote. Its folder is Sent.
const ownMail = "sent"

// shelved calls "each" for all mails, with the protected group if the mail can move and come back.
func (ix *index) shelved(each func(group string, it *Item)) {
	kinds := map[string]string{}
	for _, r := range ix.rows {
		if r.Group == Protected && len(r.Reasons) > 0 {
			kinds[r.Key] = r.Reasons[0]
		} else if r.Mine {
			kinds[r.Key] = ownMail
		}
	}
	for _, it := range ix.items {
		k := kinds[it.Key]
		if it.msg.MessageID == "" || k == ownMail && it.Folder == "" && !it.msg.Kept {
			k = ""
		}
		each(k, it)
	}
}

// Shelves lists the protected groups of each account, and where their mail is.
func (a *App) Shelves() ([]Shelf, error) {
	ix, err := a.indexed()
	if err != nil {
		return nil, err
	}
	policy, err := a.st.Policy()
	if err != nil {
		return nil, err
	}
	// Each account gets each group that is on, also without mail, so all accounts look the same.
	out := []Shelf{}
	for _, ac := range ix.accounts {
		for _, n := range policy.Names() {
			if classify.Named(n) && !policy[n].Off {
				out = append(out, Shelf{ac.ID, n, map[string]int{}})
			}
		}
	}
	sent := map[int64]bool{}
	for _, ac := range ix.accounts {
		sent[ac.ID] = ac.Host != "imap.gmail.com" && roleFolder(ac, "sent") != ""
	}
	ix.shelved(func(group string, it *Item) {
		if group == ownMail && !sent[it.Account] {
			group = ""
		}
		i := slices.IndexFunc(out, func(s Shelf) bool { return s.Account == it.Account && s.Group == group })
		if i < 0 {
			i = len(out)
			out = append(out, Shelf{it.Account, group, map[string]int{}})
		}
		out[i].Places[it.Folder]++
	})
	slices.SortFunc(out, func(x, y Shelf) int {
		return cmp.Or(cmp.Compare(x.Account, y.Account), cmp.Compare(x.Group, y.Group))
	})
	return out, nil
}

// Shelve gives the mail server the same folders as the groups, for each account in the
// list. With "tidy", it then deletes the old folders that are empty. The user can start it again.
func (a *App) Shelve(list []Shelving, tidy bool) (*Result, error) {
	defer a.begin()()
	if len(list) == 0 {
		return nil, errFolder
	}
	var accounts []int64
	for i, q := range list {
		if list[i].Folder = strings.TrimSpace(q.Folder); q.Group == ownMail {
			ac, err := a.account(q.Account)
			if err != nil {
				return nil, err
			}
			if list[i].Folder = roleFolder(ac, "sent"); list[i].Folder == "" {
				return nil, errFolder
			}
		}
		if list[i].Folder == "" {
			return nil, errFolder
		}
		if q.Group == ownMail {
			// Sent is always there.
		} else if err := a.checkGroup(q.Group); err != nil {
			return nil, err
		}
		if _, err := a.account(q.Account); err != nil {
			return nil, err
		}
		if !slices.Contains(accounts, q.Account) {
			accounts = append(accounts, q.Account)
		}
	}
	res := &Result{Errors: []string{}}
	for _, acct := range accounts {
		mine := slices.DeleteFunc(slices.Clone(list), func(q Shelving) bool { return q.Account != acct })
		if err := a.shelve(acct, mine, tidy, false, res); err != nil {
			if len(accounts) == 1 {
				return nil, err
			}
			ac, _ := a.account(acct)
			res.Errors = append(res.Errors, ac.Name+": "+err.Error())
		}
	}
	return res, nil
}

func (a *App) shelve(acct int64, list []Shelving, tidy, auto bool, res *Result) error {
	ac, err := a.account(acct)
	if err != nil {
		return err
	}
	s, release, err := a.lease(ac)
	if err != nil {
		return err
	}
	defer release()
	a.index.drop()
	ix, err := a.indexed()
	if err != nil {
		return err
	}
	undone := map[string]bool{}
	if auto { // a mail that the user brought back stays
		if undone, err = a.st.Undone(acct); err != nil {
			return err
		}
	}
	jobs := map[string]job{}
	ix.shelved(func(group string, it *Item) {
		if it.Account == acct && !undone[it.msg.MessageID] {
			j := jobs[group]
			j.msgs = append(j.msgs, it.msg)
			jobs[group] = j
		}
	})
	// First all folders, so that a bad name stops it before a mail moves.
	for i, q := range list {
		if q.Group == ownMail {
			continue
		}
		if list[i].Folder, err = a.shelfFolder(s, acct, q.Folder); err != nil {
			return err
		}
	}
	if s.Gmail() { // from now on, the scan reads these labels too, so the mail stays in its group
		names, err := a.labelsOf(acct)
		if err != nil {
			return err
		}
		for _, q := range list {
			if !slices.Contains(names, q.Folder) {
				names = append(names, q.Folder)
			}
		}
		if err := a.st.SetPref(labelPref(acct), strings.Join(names, "\n")); err != nil {
			return err
		}
	}
	failed := len(res.Errors)
	for i, q := range list {
		a.say("%s: folder %d of %d", ac.Name, i+1, len(list))
		j := jobs[q.Group]
		j.msgs = slices.DeleteFunc(j.msgs, func(m *classify.Msg) bool { return m.Folder == q.Folder })
		j.title, j.all = q.Folder, true
		n, err := a.moveTo(ac, []job{j}, auto, store.ToFolder, q.Folder)
		res.Filed += n
		if err != nil {
			res.Errors = append(res.Errors, ac.Name+", "+q.Folder+": "+err.Error())
		}
	}
	if !auto && len(res.Errors) == failed {
		b, err := json.Marshal(slices.DeleteFunc(slices.Clone(list), func(q Shelving) bool { return q.Group == ownMail }))
		if err = errors.Join(err, a.st.SetPref(shelfPref(acct), string(b))); err != nil {
			return err
		}
	}
	if tidy && len(res.Errors) == failed {
		n, err := a.tidy(s, ac, list, res)
		res.Folders += n
		if err != nil {
			res.Errors = append(res.Errors, ac.Name+": "+err.Error())
		}
	}
	if ac, err = a.account(acct); err == nil {
		err = a.resync(ac)
	}
	if err != nil {
		res.Errors = append(res.Errors, ac.Name+": "+err.Error())
	}
	return nil
}

// labelsOf lists the Gmail labels that the app uses as folders. Other labels do not count:
// their mail is often also in the inbox.
func (a *App) labelsOf(acct int64) ([]string, error) {
	prefs, err := a.st.Prefs()
	if err != nil || prefs[labelPref(acct)] == "" {
		return nil, err
	}
	return strings.Split(prefs[labelPref(acct)], "\n"), nil
}

// shelfFolder finds the folder of the user with this name, or makes it.
func (a *App) shelfFolder(s *mailbox.Session, acct int64, name string) (string, error) {
	ac, err := a.account(acct)
	if err != nil {
		return "", err
	}
	for _, f := range ac.Folders {
		if strings.EqualFold(f.Name, name) {
			if f.Role != "" {
				return "", errFolder
			}
			return f.Name, s.Recreate(f.Name) // the user can have removed it since the scan
		}
	}
	full, err := s.CreateFolder("", name)
	if err != nil {
		return "", err
	}
	return full, a.st.SaveFolderList(acct, append(slices.Clone(ac.Folders), store.Folder{Name: full, Local: true}))
}

// tidy deletes the old folders, and then their parents. Their mail goes to the inbox first.
// The server is asked, not the local list. A folder that still has mail always stays.
func (a *App) tidy(s *mailbox.Session, ac store.Account, keep []Shelving, res *Result) (gone int, err error) {
	acct := ac.ID
	var kept []string // folders that the provider does not let go. It can change its mind, so each run asks again.
	defer func() { err = errors.Join(err, a.st.SetPref(keptPref(acct), strings.Join(kept, "\n"))) }()
	names, err := s.UserFolders([]string{ac.Archive})
	if err != nil {
		return 0, err
	}
	doubles, err := s.Doubles() // these go only if they are empty
	if err != nil {
		return 0, err
	}
	names = slices.DeleteFunc(append(names, doubles...), func(n string) bool {
		return n == ac.Archive || byProvider.MatchString(n) || slices.ContainsFunc(strings.Split(ac.Spam, "\n"), func(x string) bool { return x == n }) ||
			slices.ContainsFunc(keep, func(q Shelving) bool { return q.Folder == n })
	})
	slices.SortFunc(names, func(x, y string) int { return cmp.Compare(len(y), len(x)) }) // parents last
	for _, name := range names {
		j, _, err := wholeFolder(s, acct, name)
		if err != nil {
			return gone, err
		}
		if n := len(j.msgs); n > 0 {
			if slices.Contains(doubles, name) {
				continue
			}
			moved, err := a.moveTo(ac, []job{j}, false, store.ToFolder, mailbox.Inbox)
			res.Filed += moved
			if err != nil {
				return gone, err
			}
			if moved < n {
				continue
			}
		}
		if inside, err := s.Inside(name); err != nil {
			return gone, err
		} else if inside {
			continue
		}
		a.reader.close(acct)
		a.threads.close(acct)
		a.live.forget(acct)
		if err := s.RemoveFolder(name); errors.Is(err, mailbox.ErrFolderOwn) {
			res.Kept = append(res.Kept, name) // the provider made it, so the others go on
			kept = append(kept, name)
			log.Printf("folder stays: %v", err)
			continue
		} else if err != nil {
			return gone, err
		}
		if err := a.st.ForgetFolder(acct, name); err != nil {
			return gone, err
		}
		gone++
	}
	return gone, nil
}

func shelfPref(acct int64) string { return "shelf:" + strconv.FormatInt(acct, 10) }
func labelPref(acct int64) string { return "labels:" + strconv.FormatInt(acct, 10) }
func keptPref(acct int64) string  { return "kept:" + strconv.FormatInt(acct, 10) }

// file moves new mail of the protected groups to the folders that the user confirmed before.
// Other mail in a folder that the provider keeps goes to the inbox, so that folder is empty.
// It runs after each scan, only if the switch is on. It deletes no folder.
func (a *App) file(ac store.Account, res *Result) error {
	prefs, err := a.st.Prefs()
	if err != nil || prefs["file"] != "1" || prefs[shelfPref(ac.ID)] == "" {
		return err
	}
	var list []Shelving
	if err := json.Unmarshal([]byte(prefs[shelfPref(ac.ID)]), &list); err != nil {
		return err
	}
	a.index.drop()
	all, err := a.Shelves()
	if err != nil {
		return err
	}
	list = slices.DeleteFunc(list, func(q Shelving) bool {
		i := slices.IndexFunc(all, func(s Shelf) bool { return s.Account == ac.ID && s.Group == q.Group })
		if i < 0 {
			return true // the group is off or gone
		}
		for f, n := range all[i].Places {
			if f != q.Folder && n > 0 {
				return false
			}
		}
		return true
	})
	if len(list) > 0 {
		if err := a.shelve(ac.ID, list, false, true, res); err != nil {
			return err
		}
	}
	return a.empty(ac, prefs[keptPref(ac.ID)], res)
}

// empty takes the rest of the mail out of the folders that the provider keeps. It does this
// one time for each mail, so it never fights with the sorting of the provider.
func (a *App) empty(ac store.Account, kept string, res *Result) error {
	if kept == "" {
		return nil
	}
	skip, err := a.st.Undone(ac.ID)
	if err != nil {
		return err
	}
	before, err := a.st.MovedTo(ac.ID, mailbox.Inbox)
	if err != nil {
		return err
	}
	a.index.drop()
	ix, err := a.indexed()
	if err != nil {
		return err
	}
	j := job{title: mailbox.Inbox, all: true}
	ix.shelved(func(group string, it *Item) {
		m := it.msg
		if it.Account == ac.ID && (group == "" || group == ownMail) && m.MessageID != "" && !skip[m.MessageID] && !before[m.MessageID] &&
			slices.ContainsFunc(strings.Split(kept, "\n"), func(k string) bool { return m.Folder == k || m.Folder != "" && strings.HasPrefix(k, m.Folder+"/") }) {
			j.msgs = append(j.msgs, m)
		}
	})
	n, err := a.moveTo(ac, []job{j}, true, store.ToFolder, mailbox.Inbox)
	res.Filed += n
	if err != nil || n == 0 {
		return err
	}
	return a.resync(ac)
}
