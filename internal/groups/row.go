package groups

import (
	"slices"
	"strconv"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/store"
)

const (
	maxLocks    = 9
	maxLockedBy = 4
)

const (
	Suspicious = iota + 1
	Protected
	Patterned
	Leftover
	Single
	People
	Spam  // the spam folder of the provider
	Other // any other folder, read live from the server
)

type Decision struct {
	Action string `json:"action"`
	RuleID int64  `json:"ruleId"`
	All    bool   `json:"all"`
}

// Row is one line in the UI: a sender, plus a pattern in group 3.
type Row struct {
	Part
	Key       string                 `json:"key"`
	Group     int                    `json:"group"`
	Kind      string                 `json:"kind"`
	Sender    string                 `json:"sender"`
	Real      string                 `json:"real,omitempty"` // the sender behind Hide My Email
	Name      string                 `json:"name"`
	Pattern   string                 `json:"pattern"`
	Holes     []pattern.Hole         `json:"holes"` // the changing places of the pattern
	Reasons   []string               `json:"reasons"`
	Counts    map[int64]int          `json:"counts"`
	Unread    map[int64]int          `json:"unread"`
	Starred   map[int64]int          `json:"starred"`
	Decisions map[int64]Decision     `json:"decisions"`
	Good      bool                   `json:"good"`           // spam that is maybe not spam
	Because   []string               `json:"because"`        // what made the mails protected
	Ours      bool                   `json:"ours,omitempty"` // spam that a rule or a click of the user put there
	Mine      bool                   `json:"mine"`           // sent mail that the user keeps in a folder
	Locks     []string               `json:"locks"`          // why: the kinds
	LockedBy  []string               `json:"lockedBy"`       // what made them locked
	Parts     map[int64]*Part        `json:"parts"`          // the same facts for one account
	Guarded   map[*classify.Msg]bool `json:"-"`
	Msgs      []*classify.Msg        `json:"-"`
}

// Part has the facts of a row that differ between accounts.
type Part struct {
	Examples []string `json:"examples"`
	Folder   string   `json:"folder"` // set if all mails are in this one folder
	Latest   int64    `json:"latest"`
	Last     string   `json:"last"`   // subject of the latest mail
	Locked   int      `json:"locked"` // mails of a pattern that no rule moves
}

func (p *Part) add(msg *classify.Msg, first bool) {
	if first {
		p.Folder = msg.Folder
	} else if p.Folder != msg.Folder {
		p.Folder = ""
	}
	if msg.Date >= p.Latest {
		p.Latest, p.Last = msg.Date, msg.Subject
	}
	if len(p.Examples) < 5 && !slices.Contains(p.Examples, msg.Subject) {
		p.Examples = append(p.Examples, msg.Subject)
	}
}

func (r *Row) add(msg *classify.Msg) {
	if len(r.Msgs) == 0 {
		r.Name, r.Real = msg.FromName, msg.Hidden()
	}
	if r.Parts == nil {
		r.Parts = map[int64]*Part{}
	}
	if r.Parts[msg.Account] == nil {
		r.Parts[msg.Account] = &Part{}
	}
	r.Part.add(msg, len(r.Msgs) == 0)
	r.Parts[msg.Account].add(msg, r.Counts[msg.Account] == 0)
	r.Msgs = append(r.Msgs, msg)
	r.Counts[msg.Account]++
	if !msg.Seen {
		r.Unread[msg.Account]++
	}
	if msg.Flagged {
		r.Starred[msg.Account]++
	}
}

func Addresses(accounts []store.Account) (out []string) {
	for _, account := range accounts {
		out = append(out, account.Username, account.FromAddr)
	}
	return
}

// Lock marks the mails that rules must not move. "Spam always" for a whole
// sender is a clear choice, so it has no lock.
func (r *Row) Lock(policy classify.Policy) {
	if slices.ContainsFunc(r.Msgs, func(msg *classify.Msg) bool { return policy.Locked(msg) != "" }) {
		r.Guarded = map[*classify.Msg]bool{}
	}
	add := func(list *[]string, text string, limit int) {
		if text != "" && len(*list) < limit && !slices.Contains(*list, text) {
			*list = append(*list, text)
		}
	}
	for _, msg := range r.Msgs {
		if why := policy.Locked(msg); why != "" {
			r.Guarded[msg] = true
			r.Locked++
			r.Parts[msg.Account].Locked++
			add(&r.Locks, why, maxLocks)
			add(&r.LockedBy, policy.BecauseLocked(msg), maxLockedBy)
		}
	}
}

// maxBecause is the number of hits that a protected row shows.
const maxBecause = 4

func (r *Row) because(reasons ...string) {
	for _, reason := range reasons {
		if !slices.Contains(r.Reasons, reason) {
			r.Reasons = append(r.Reasons, reason)
		}
	}
}

// SentKey starts the key of a row with sent mail. That is no person.
var SentKey = strconv.Itoa(People) + "|sent|"

// OwnMail is the group of mail that the user wrote. Its folder is Sent.
const OwnMail = "sent"
