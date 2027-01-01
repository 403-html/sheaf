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
func (ix *index) shelved(each func(group string, item *Item)) {
	kinds := map[string]string{}
	for _, row := range ix.rows {
		if row.Group == Protected && len(row.Reasons) > 0 {
			kinds[row.Key] = row.Reasons[0]
		} else if row.Mine {
			kinds[row.Key] = ownMail
		}
	}
	for _, item := range ix.items {
		kind := kinds[item.Key]
		if item.msg.MessageID == "" || kind == ownMail && item.Folder == "" && !item.msg.Kept {
			kind = ""
		}
		each(kind, item)
	}
}

// Shelves lists the protected groups of each account, and where their mail is.
func (a *App) Shelves() ([]Shelf, error) {
	index, err := a.indexed()
	if err != nil {
		return nil, err
	}
	policy, err := a.st.Policy()
	if err != nil {
		return nil, err
	}
	// Each account gets each group that is on, also without mail, so all accounts look the same.
	out := []Shelf{}
	for _, account := range index.accounts {
		for _, name := range policy.Names() {
			if classify.Named(name) && !policy[name].Off {
				out = append(out, Shelf{account.ID, name, map[string]int{}})
			}
		}
	}
	sent := map[int64]bool{}
	for _, account := range index.accounts {
		sent[account.ID] = account.Host != "imap.gmail.com" && roleFolder(account, mailbox.RoleSent) != ""
	}
	index.shelved(func(group string, item *Item) {
		if group == ownMail && !sent[item.Account] {
			group = ""
		}
		i := slices.IndexFunc(out, func(shelf Shelf) bool { return shelf.Account == item.Account && shelf.Group == group })
		if i < 0 {
			i = len(out)
			out = append(out, Shelf{item.Account, group, map[string]int{}})
		}
		out[i].Places[item.Folder]++
	})
	slices.SortFunc(out, func(first, second Shelf) int {
		return cmp.Or(cmp.Compare(first.Account, second.Account), cmp.Compare(first.Group, second.Group))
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
	for i, shelving := range list {
		if list[i].Folder = strings.TrimSpace(shelving.Folder); shelving.Group == ownMail {
			account, err := a.account(shelving.Account)
			if err != nil {
				return nil, err
			}
			if list[i].Folder = roleFolder(account, mailbox.RoleSent); list[i].Folder == "" {
				return nil, errFolder
			}
		}
		if list[i].Folder == "" {
			return nil, errFolder
		}
		if shelving.Group == ownMail {
			// Sent is always there.
		} else if err := a.checkGroup(shelving.Group); err != nil {
			return nil, err
		}
		if _, err := a.account(shelving.Account); err != nil {
			return nil, err
		}
		if !slices.Contains(accounts, shelving.Account) {
			accounts = append(accounts, shelving.Account)
		}
	}
	res := &Result{Errors: []string{}}
	for _, acct := range accounts {
		mine := slices.DeleteFunc(slices.Clone(list), func(shelving Shelving) bool { return shelving.Account != acct })
		if err := a.shelve(acct, mine, tidy, false, res); err != nil {
			if len(accounts) == 1 {
				return nil, err
			}
			account, _ := a.account(acct)
			res.Errors = append(res.Errors, account.Name+": "+err.Error())
		}
	}
	return res, nil
}

func (a *App) shelve(acct int64, list []Shelving, tidy, auto bool, res *Result) error {
	account, err := a.account(acct)
	if err != nil {
		return err
	}
	session, release, err := a.lease(account)
	if err != nil {
		return err
	}
	defer release()
	a.index.drop()
	index, err := a.indexed()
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
	index.shelved(func(group string, item *Item) {
		if item.Account == acct && !undone[item.msg.MessageID] {
			job := jobs[group]
			job.msgs = append(job.msgs, item.msg)
			jobs[group] = job
		}
	})
	// First all folders, so that a bad name stops it before a mail moves.
	for i, shelving := range list {
		if shelving.Group == ownMail {
			continue
		}
		if list[i].Folder, err = a.shelfFolder(session, acct, shelving.Folder); err != nil {
			return err
		}
	}
	if session.Gmail() { // from now on, the scan reads these labels too, so the mail stays in its group
		names, err := a.labelsOf(acct)
		if err != nil {
			return err
		}
		for _, shelving := range list {
			if !slices.Contains(names, shelving.Folder) {
				names = append(names, shelving.Folder)
			}
		}
		if err := a.st.SetPref(labelPref(acct), strings.Join(names, "\n")); err != nil {
			return err
		}
	}
	failed := len(res.Errors)
	for i, shelving := range list {
		a.say("%s: folder %d of %d", account.Name, i+1, len(list))
		todo := jobs[shelving.Group]
		todo.msgs = slices.DeleteFunc(todo.msgs, func(msg *classify.Msg) bool { return msg.Folder == shelving.Folder })
		todo.title, todo.all = shelving.Folder, true
		moved, err := a.moveTo(account, []job{todo}, auto, store.ToFolder, shelving.Folder)
		res.Filed += moved
		if err != nil {
			res.Errors = append(res.Errors, account.Name+", "+shelving.Folder+": "+err.Error())
		}
	}
	if !auto && len(res.Errors) == failed {
		data, err := json.Marshal(slices.DeleteFunc(slices.Clone(list), func(shelving Shelving) bool { return shelving.Group == ownMail }))
		if err = errors.Join(err, a.st.SetPref(shelfPref(acct), string(data))); err != nil {
			return err
		}
	}
	if tidy && len(res.Errors) == failed {
		moved, err := a.tidy(session, account, list, res)
		res.Folders += moved
		if err != nil {
			res.Errors = append(res.Errors, account.Name+": "+err.Error())
		}
	}
	if account, err = a.account(acct); err == nil {
		err = a.resync(account)
	}
	if err != nil {
		res.Errors = append(res.Errors, account.Name+": "+err.Error())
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
func (a *App) shelfFolder(session *mailbox.Session, acct int64, name string) (string, error) {
	account, err := a.account(acct)
	if err != nil {
		return "", err
	}
	for _, folder := range account.Folders {
		if strings.EqualFold(folder.Name, name) {
			if folder.Role != "" {
				return "", errFolder
			}
			return folder.Name, session.Recreate(folder.Name) // the user can have removed it since the scan
		}
	}
	full, err := session.CreateFolder("", name)
	if err != nil {
		return "", err
	}
	return full, a.st.SaveFolderList(acct, append(slices.Clone(account.Folders), store.Folder{Name: full, Local: true}))
}

// tidy deletes the old folders, and then their parents. Their mail goes to the inbox first.
// The server is asked, not the local list. A folder that still has mail always stays.
func (a *App) tidy(session *mailbox.Session, account store.Account, keep []Shelving, res *Result) (gone int, err error) {
	acct := account.ID
	var kept []string // folders that the provider does not let go. It can change its mind, so each run asks again.
	defer func() { err = errors.Join(err, a.st.SetPref(keptPref(acct), strings.Join(kept, "\n"))) }()
	names, err := session.UserFolders([]string{account.Archive})
	if err != nil {
		return 0, err
	}
	doubles, err := session.Doubles() // these go only if they are empty
	if err != nil {
		return 0, err
	}
	names = slices.DeleteFunc(append(names, doubles...), func(folder string) bool {
		return folder == account.Archive || byProvider.MatchString(folder) || slices.ContainsFunc(strings.Split(account.Spam, "\n"), func(spam string) bool { return spam == folder }) ||
			slices.ContainsFunc(keep, func(shelving Shelving) bool { return shelving.Folder == folder })
	})
	slices.SortFunc(names, func(first, second string) int { return cmp.Compare(len(second), len(first)) }) // parents last
	for _, name := range names {
		todo, _, err := wholeFolder(session, acct, name)
		if err != nil {
			return gone, err
		}
		if size := len(todo.msgs); size > 0 {
			if slices.Contains(doubles, name) {
				continue
			}
			moved, err := a.moveTo(account, []job{todo}, false, store.ToFolder, mailbox.Inbox)
			res.Filed += moved
			if err != nil {
				return gone, err
			}
			if moved < size {
				continue
			}
		}
		if inside, err := session.Inside(name); err != nil {
			return gone, err
		} else if inside {
			continue
		}
		a.reader.close(acct)
		a.threads.close(acct)
		a.live.forget(acct)
		if err := session.RemoveFolder(name); errors.Is(err, mailbox.ErrFolderOwn) {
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
func (a *App) file(account store.Account, res *Result) error {
	prefs, err := a.st.Prefs()
	if err != nil || prefs["file"] != "1" || prefs[shelfPref(account.ID)] == "" {
		return err
	}
	var list []Shelving
	if err := json.Unmarshal([]byte(prefs[shelfPref(account.ID)]), &list); err != nil {
		return err
	}
	a.index.drop()
	all, err := a.Shelves()
	if err != nil {
		return err
	}
	list = slices.DeleteFunc(list, func(shelving Shelving) bool {
		i := slices.IndexFunc(all, func(shelf Shelf) bool { return shelf.Account == account.ID && shelf.Group == shelving.Group })
		if i < 0 {
			return true // the group is off or gone
		}
		for place, number := range all[i].Places {
			if place != shelving.Folder && number > 0 {
				return false
			}
		}
		return true
	})
	if len(list) > 0 {
		if err := a.shelve(account.ID, list, false, true, res); err != nil {
			return err
		}
	}
	return a.empty(account, prefs[keptPref(account.ID)], res)
}

// empty takes the rest of the mail out of the folders that the provider keeps. It does this
// one time for each mail, so it never fights with the sorting of the provider.
func (a *App) empty(account store.Account, kept string, res *Result) error {
	if kept == "" {
		return nil
	}
	skip, err := a.st.Undone(account.ID)
	if err != nil {
		return err
	}
	before, err := a.st.MovedTo(account.ID, mailbox.Inbox)
	if err != nil {
		return err
	}
	a.index.drop()
	index, err := a.indexed()
	if err != nil {
		return err
	}
	todo := job{title: mailbox.Inbox, all: true}
	index.shelved(func(group string, item *Item) {
		msg := item.msg
		if item.Account == account.ID && (group == "" || group == ownMail) && msg.MessageID != "" && !skip[msg.MessageID] && !before[msg.MessageID] &&
			slices.ContainsFunc(strings.Split(kept, "\n"), func(name string) bool {
				return msg.Folder == name || msg.Folder != "" && strings.HasPrefix(name, msg.Folder+"/")
			}) {
			todo.msgs = append(todo.msgs, msg)
		}
	})
	moved, err := a.moveTo(account, []job{todo}, true, store.ToFolder, mailbox.Inbox)
	res.Filed += moved
	if err != nil || moved == 0 {
		return err
	}
	return a.resync(account)
}
