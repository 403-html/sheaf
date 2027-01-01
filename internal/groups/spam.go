package groups

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/pattern"
	"github.com/403-html/sheaf/internal/store"
)

// Bans reports a rule that sends a whole sender to spam.
func Bans(rule store.Rule) bool { return rule.Action == store.DoSpam && rule.Pattern == pattern.Rest }

// OurSpam reports spam that the user already decided about: Sheaf moved it, or a "Spam always" rule fits.
func OurSpam(rules []store.Rule, sent map[string]bool) func(*classify.Msg) bool {
	bySender := map[string][]store.Rule{}
	for _, rule := range rules {
		if rule.Action == store.DoSpam {
			bySender[rule.Sender] = append(bySender[rule.Sender], rule)
		}
	}
	return func(msg *classify.Msg) bool {
		return msg.MessageID != "" && sent[store.MailKey(msg.Account, msg.MessageID)] || slices.ContainsFunc(bySender[msg.FromAddr], func(rule store.Rule) bool {
			return (rule.Account == 0 || rule.Account == msg.Account) && pattern.Match(strings.Fields(rule.Pattern), pattern.Parse(msg.Subject))
		})
	}
}

// SpamRows groups the spam folder by sender. The provider can be wrong, so
// a sender that also writes to the inbox is marked, unless it looks fake.
// Mail that the user or a rule sent there gets its own row.
func SpamRows(spam, inbox []*classify.Msg, ours func(*classify.Msg) bool, policy classify.Policy, accounts []store.Account) []*Row {
	known := classify.NewKnown(inbox, policy, Addresses(accounts)...)
	friends := map[string]bool{}
	for _, msg := range inbox {
		friends[msg.Kind+"\n"+msg.FromAddr] = true
	}
	rows := map[string]*Row{}
	var out []*Row
	for _, msg := range spam {
		key, own := fmt.Sprintf("%d|%s|%s|", Spam, msg.Kind, msg.FromAddr), ours(msg)
		if own {
			key += "ours"
		}
		row := rows[key]
		if row == nil {
			row = &Row{Key: key, Group: Spam, Kind: msg.Kind, Sender: msg.FromAddr, Reasons: []string{}, Ours: own, Good: !own && friends[msg.Kind+"\n"+msg.FromAddr],
				Counts: map[int64]int{}, Unread: map[int64]int{}, Starred: map[int64]int{}, Decisions: map[int64]Decision{}}
			rows[key] = row
			out = append(out, row)
		}
		row.add(msg)
		for _, why := range known.Suspicious(msg) {
			row.Good = false
			if !slices.Contains(row.Reasons, why) {
				row.Reasons = append(row.Reasons, why)
			}
		}
	}
	for _, row := range out {
		if row.Good {
			row.Reasons = append(row.Reasons, "This sender also writes to your inbox")
		}
	}
	sort.SliceStable(out, func(i, other int) bool { return out[i].Good && !out[other].Good })
	return out
}
