package shelves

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
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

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

// shelved calls "each" for all mails, with the protected group if the mail can move and come back.
func shelved(lists *core.Index, each func(group string, item *core.Item)) {
	kinds := map[string]string{}
	for _, row := range lists.Rows {
		if row.Group == groups.Protected && len(row.Reasons) > 0 {
			kinds[row.Key] = row.Reasons[0]
		} else if row.Mine {
			kinds[row.Key] = groups.OwnMail
		}
	}
	for _, item := range lists.Items {
		kind := kinds[item.Key]
		if item.Msg.MessageID == "" || kind == groups.OwnMail && item.Folder == "" && !item.Msg.Kept {
			kind = ""
		}
		each(kind, item)
	}
}

// Shelves lists the protected groups of each account, and where their mail is.
func (s *Shelver) Shelves() ([]Shelf, error) {
	index, err := s.Indexed()
	if err != nil {
		return nil, err
	}
	policy, err := s.Store.Policy()
	if err != nil {
		return nil, err
	}
	// Each account gets each group that is on, also without mail, so all accounts look the same.
	out := []Shelf{}
	for _, account := range index.Accounts {
		for _, name := range policy.Names() {
			if classify.Named(name) && !policy[name].Off {
				out = append(out, Shelf{account.ID, name, map[string]int{}})
			}
		}
	}
	sent := map[int64]bool{}
	for _, account := range index.Accounts {
		sent[account.ID] = account.Host != "imap.gmail.com" && core.RoleFolder(account, mailbox.RoleSent) != ""
	}
	shelved(index, func(group string, item *core.Item) {
		if group == groups.OwnMail && !sent[item.Account] {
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
func (s *Shelver) Shelve(list []Shelving, tidy bool) (*core.Result, error) {
	defer s.Begin()()
	if len(list) == 0 {
		return nil, core.ErrFolder
	}
	var accounts []int64
	for i, shelving := range list {
		if list[i].Folder = strings.TrimSpace(shelving.Folder); shelving.Group == groups.OwnMail {
			account, err := s.Account(shelving.Account)
			if err != nil {
				return nil, err
			}
			if list[i].Folder = core.RoleFolder(account, mailbox.RoleSent); list[i].Folder == "" {
				return nil, core.ErrFolder
			}
		}
		if list[i].Folder == "" {
			return nil, core.ErrFolder
		}
		if shelving.Group == groups.OwnMail {
			// Sent is always there.
		} else if err := s.CheckGroup(shelving.Group); err != nil {
			return nil, err
		}
		if _, err := s.Account(shelving.Account); err != nil {
			return nil, err
		}
		if !slices.Contains(accounts, shelving.Account) {
			accounts = append(accounts, shelving.Account)
		}
	}
	res := &core.Result{Errors: []string{}}
	for _, acct := range accounts {
		mine := slices.DeleteFunc(slices.Clone(list), func(shelving Shelving) bool { return shelving.Account != acct })
		if err := s.shelve(acct, mine, tidy, false, res); err != nil {
			if len(accounts) == 1 {
				return nil, err
			}
			account, _ := s.Account(acct)
			res.Errors = append(res.Errors, account.Name+": "+err.Error())
		}
	}
	return res, nil
}

func (s *Shelver) shelve(acct int64, list []Shelving, tidy, auto bool, res *core.Result) error {
	account, err := s.Account(acct)
	if err != nil {
		return err
	}
	session, release, err := s.Lease(account)
	if err != nil {
		return err
	}
	defer release()
	jobs, err := s.shelfJobs(acct, auto)
	if err != nil {
		return err
	}
	if err := s.makeShelves(session, acct, list); err != nil {
		return err
	}
	failed := len(res.Errors)
	for i, shelving := range list {
		s.Say("%s: folder %d of %d", account.Name, i+1, len(list))
		todo := jobs[shelving.Group]
		todo.Msgs = slices.DeleteFunc(todo.Msgs, func(msg *classify.Msg) bool { return msg.Folder == shelving.Folder })
		todo.Title, todo.All = shelving.Folder, true
		moved, err := s.MoveTo(account, []core.Job{todo}, auto, store.ToFolder, shelving.Folder)
		res.Filed += moved
		if err != nil {
			res.Errors = append(res.Errors, account.Name+", "+shelving.Folder+": "+err.Error())
		}
	}
	if !auto && len(res.Errors) == failed {
		data, err := json.Marshal(slices.DeleteFunc(slices.Clone(list), func(shelving Shelving) bool { return shelving.Group == groups.OwnMail }))
		if err = errors.Join(err, s.Store.SetPref(shelfPref(acct), string(data))); err != nil {
			return err
		}
	}
	if tidy && len(res.Errors) == failed {
		moved, err := s.tidy(session, account, list, res)
		res.Folders += moved
		if err != nil {
			res.Errors = append(res.Errors, account.Name+": "+err.Error())
		}
	}
	if account, err = s.Account(acct); err == nil {
		err = s.Resync(account)
	}
	if err != nil {
		res.Errors = append(res.Errors, account.Name+": "+err.Error())
	}
	return nil
}

// shelfJobs collects the mails of each group. An automatic run leaves a mail that the user brought back.
func (s *Shelver) shelfJobs(acct int64, auto bool) (map[string]core.Job, error) {
	s.Lists.Drop()
	index, err := s.Indexed()
	if err != nil {
		return nil, err
	}
	undone := map[string]bool{}
	if auto {
		if undone, err = s.Store.Undone(acct); err != nil {
			return nil, err
		}
	}
	jobs := map[string]core.Job{}
	shelved(index, func(group string, item *core.Item) {
		if item.Account == acct && !undone[item.Msg.MessageID] {
			job := jobs[group]
			job.Msgs = append(job.Msgs, item.Msg)
			jobs[group] = job
		}
	})
	return jobs, nil
}

// makeShelves makes all folders first, so that a bad name stops it before a mail moves.
func (s *Shelver) makeShelves(session *mailbox.Session, acct int64, list []Shelving) (err error) {
	for i, shelving := range list {
		if shelving.Group == groups.OwnMail {
			continue
		}
		if list[i].Folder, err = s.shelfFolder(session, acct, shelving.Folder); err != nil {
			return err
		}
	}
	if !session.Gmail() {
		return nil
	}
	// From now on, the scan reads these labels too, so the mail stays in its group.
	names, err := s.LabelsOf(acct)
	if err != nil {
		return err
	}
	for _, shelving := range list {
		if !slices.Contains(names, shelving.Folder) {
			names = append(names, shelving.Folder)
		}
	}
	return s.Store.SetPref(core.LabelPref(acct), strings.Join(names, "\n"))
}

// shelfFolder finds the folder of the user with this name, or makes it.
func (s *Shelver) shelfFolder(session *mailbox.Session, acct int64, name string) (string, error) {
	account, err := s.Account(acct)
	if err != nil {
		return "", err
	}
	for _, folder := range account.Folders {
		if strings.EqualFold(folder.Name, name) {
			if folder.Role != "" {
				return "", core.ErrFolder
			}
			return folder.Name, session.Recreate(folder.Name) // the user can have removed it since the scan
		}
	}
	full, err := session.CreateFolder("", name)
	if err != nil {
		return "", err
	}
	return full, s.Store.SaveFolderList(acct, append(slices.Clone(account.Folders), store.Folder{Name: full, Local: true}))
}

// tidy deletes the old folders, and then their parents. Their mail goes to the inbox first.
// The server is asked, not the local list. A folder that still has mail always stays.
func (s *Shelver) tidy(session *mailbox.Session, account store.Account, keep []Shelving, res *core.Result) (gone int, err error) {
	var kept []string // folders that the provider does not let go. It can change its mind, so each run asks again.
	defer func() { err = errors.Join(err, s.Store.SetPref(keptPref(account.ID), strings.Join(kept, "\n"))) }()
	names, err := session.UserFolders([]string{account.Archive})
	if err != nil {
		return 0, err
	}
	doubles, err := session.Doubles() // these go only if they are empty
	if err != nil {
		return 0, err
	}
	spam := strings.Split(account.Spam, "\n")
	names = slices.DeleteFunc(append(names, doubles...), func(folder string) bool {
		return folder == account.Archive || byProvider.MatchString(folder) || slices.Contains(spam, folder) ||
			slices.ContainsFunc(keep, func(shelving Shelving) bool { return shelving.Folder == folder })
	})
	slices.SortFunc(names, func(first, second string) int { return cmp.Compare(len(second), len(first)) }) // parents last
	for _, name := range names {
		isEmpty, err := s.emptied(session, account, name, slices.Contains(doubles, name), res)
		if err != nil {
			return gone, err
		}
		if !isEmpty {
			continue
		}
		switch err := s.removeFolder(session, account.ID, name); {
		case errors.Is(err, mailbox.ErrFolderOwn):
			res.Kept = append(res.Kept, name) // the provider made it, so the others go on
			kept = append(kept, name)
			log.Printf("folder stays: %v", err)
		case err != nil:
			return gone, err
		default:
			gone++
		}
	}
	return gone, nil
}

// emptied moves the mail of a folder to the inbox. It is true if the folder has no mail and no folder now.
func (s *Shelver) emptied(session *mailbox.Session, account store.Account, name string, isDouble bool, res *core.Result) (bool, error) {
	todo, _, err := wholeFolder(session, account.ID, name)
	if err != nil {
		return false, err
	}
	if size := len(todo.Msgs); size > 0 {
		if isDouble {
			return false, nil
		}
		moved, err := s.MoveTo(account, []core.Job{todo}, false, store.ToFolder, mailbox.Inbox)
		res.Filed += moved
		if err != nil || moved < size {
			return false, err
		}
	}
	inside, err := session.Inside(name)
	return err == nil && !inside, err
}

// removeFolder first closes our other connections, because they can have the folder open.
func (s *Shelver) removeFolder(session *mailbox.Session, acct int64, name string) error {
	s.Reader.Close(acct)
	s.Threads.Close(acct)
	s.Live.Forget(acct)
	if err := session.RemoveFolder(name); err != nil {
		return err
	}
	return s.Store.ForgetFolder(acct, name)
}

func shelfPref(acct int64) string { return "shelf:" + strconv.FormatInt(acct, 10) }

func keptPref(acct int64) string { return "kept:" + strconv.FormatInt(acct, 10) }

// FileNew moves new mail of the protected groups to the folders that the user confirmed before.
// Other mail in a folder that the provider keeps goes to the inbox, so that folder is empty.
// It runs after each scan, only if the switch is on. It deletes no folder.
func (s *Shelver) FileNew(account store.Account, res *core.Result) error {
	prefs, err := s.Store.Prefs()
	if err != nil || prefs["file"] != "1" || prefs[shelfPref(account.ID)] == "" {
		return err
	}
	var list []Shelving
	if err := json.Unmarshal([]byte(prefs[shelfPref(account.ID)]), &list); err != nil {
		return err
	}
	s.Lists.Drop()
	all, err := s.Shelves()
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
		if err := s.shelve(account.ID, list, false, true, res); err != nil {
			return err
		}
	}
	return s.empty(account, prefs[keptPref(account.ID)], res)
}

// empty takes the rest of the mail out of the folders that the provider keeps. It does this
// one time for each mail, so it never fights with the sorting of the provider.
func (s *Shelver) empty(account store.Account, kept string, res *core.Result) error {
	if kept == "" {
		return nil
	}
	skip, skipErr := s.Store.Undone(account.ID)
	before, beforeErr := s.Store.MovedTo(account.ID, mailbox.Inbox)
	if err := errors.Join(skipErr, beforeErr); err != nil {
		return err
	}
	s.Lists.Drop()
	index, err := s.Indexed()
	if err != nil {
		return err
	}
	names := strings.Split(kept, "\n")
	todo := core.Job{Title: mailbox.Inbox, All: true}
	shelved(index, func(group string, item *core.Item) {
		msg := item.Msg
		if item.Account != account.ID || group != "" && group != groups.OwnMail || msg.MessageID == "" || skip[msg.MessageID] || before[msg.MessageID] {
			return
		}
		if slices.ContainsFunc(names, func(name string) bool {
			return msg.Folder == name || msg.Folder != "" && strings.HasPrefix(name, msg.Folder+"/")
		}) {
			todo.Msgs = append(todo.Msgs, msg)
		}
	})
	moved, err := s.MoveTo(account, []core.Job{todo}, true, store.ToFolder, mailbox.Inbox)
	res.Filed += moved
	if err != nil || moved == 0 {
		return err
	}
	return s.Resync(account)
}
