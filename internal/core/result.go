package core

import (
	"strings"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/store"
)

type Result struct {
	New      int      `json:"new"`
	Archived int      `json:"archived"`
	Deleted  int      `json:"deleted"`
	Spam     int      `json:"spam"`
	Filed    int      `json:"filed"`          // to a folder of the user
	Folders  int      `json:"folders"`        // old folders deleted
	Kept     []string `json:"kept,omitempty"` // folders that the provider does not let go
	Skipped  int      `json:"skipped"`
	Restored int      `json:"restored"`
	Missing  int      `json:"missing"` // undo did not find them
	Held     int      `json:"held"`    // in folders without rules
	Locked   int      `json:"locked"`  // they look protected
	Errors   []string `json:"errors"`
}

// Count adds moved mails to the number of their target.
func (r *Result) Count(to, count int) {
	switch to {
	case store.ToTrash:
		r.Deleted += count
	case store.ToSpam:
		r.Spam += count
	case store.ToFolder:
		r.Filed += count
	default:
		r.Archived += count
	}
}

// Ruleless lists the folders that no archive rule touches.
func Ruleless(account store.Account) map[string]bool {
	out := map[string]bool{}
	for _, name := range strings.Split(account.RulesOff, "\n") {
		if name != "" {
			out[name] = true
		}
	}
	return out
}

// Movable excludes starred mails, and mails that undo could not find again.
func Movable(msg *classify.Msg, keepStarred bool) bool {
	return !(msg.Flagged && keepStarred) && msg.MessageID != ""
}

// Move takes inbox mails to the archive, trash or spam, and logs them for undo.
func (c *Core) Move(account store.Account, jobs []Job, automatic bool, to int) (int, error) {
	return c.MoveTo(account, jobs, automatic, to, "")
}

// MoveJobs moves the mails of several rows. "of" gives the result of a job.
func (c *Core) MoveJobs(accounts []store.Account, jobs map[int64][]Job, to int, resultOf func(account int64, index int) *Result) {
	for _, account := range accounts {
		list := jobs[account.ID]
		size := make([]int, len(list))
		for index := range list {
			size[index] = len(list[index].Msgs)
		}
		_, err := c.Move(account, list, false, to)
		for index, job := range list {
			res := resultOf(account.ID, index)
			res.Count(to, job.moved)
			res.Skipped += size[index] - job.moved
			if err != nil && job.moved < size[index] {
				res.Errors = append(res.Errors, account.Name+": "+err.Error())
			}
		}
	}
}

// codes finds login codes between other mails, so that one click does not take
// them too. In a row with only codes, the user sees what moves.
func (c *Core) codes(row *groups.Row) map[*classify.Msg]bool {
	policy, err := c.Store.Policy()
	out := map[*classify.Msg]bool{}
	for _, msg := range row.Msgs {
		if err != nil || policy.Locked(msg) == classify.NameSecurity {
			out[msg] = true
		}
	}
	if err == nil && len(out) == len(row.Msgs) {
		return nil
	}
	return out
}

// staying are the mails of a row that do not move.
func (c *Core) staying(row *groups.Row, asked Ask) map[*classify.Msg]bool {
	switch {
	case !asked.Rule && asked.To == store.ToArchive:
		return c.codes(row)
	case asked.To == store.ToSpam && row.Pattern == pattern.Rest:
		return nil
	}
	return row.Guarded
}

// Ask is what the user wants for the mails of a row.
type Ask struct {
	Account int64 // 0: all accounts
	Rule    bool  // a rule asks, not the user
	To      int
}

// RowJobs lists the mails of one row that can move, for each account. Account 0 means all accounts.
// A rule skips the folders where the user switched the rules off.
func (c *Core) RowJobs(res *Result, row *groups.Row, accounts []store.Account, asked Ask) map[int64]Job {
	title := row.Sender
	if row.Pattern != "" {
		title += ": " + row.Pattern
	}
	stay := c.staying(row, asked)
	out := map[int64]Job{}
	for _, owner := range accounts {
		if asked.Account != 0 && asked.Account != owner.ID {
			continue
		}
		var held map[string]bool // only rules leave these folders alone
		if asked.Rule {
			held = Ruleless(owner)
		}
		extra := Job{Title: title}
		for _, msg := range row.Msgs {
			switch {
			case msg.Account != owner.ID:
			case held[msg.Folder]:
				res.Held++
			case stay[msg]:
				res.Locked++
			default:
				extra.Msgs = append(extra.Msgs, msg)
			}
		}
		if len(extra.Msgs) > 0 {
			out[owner.ID] = extra
		}
	}
	return out
}
