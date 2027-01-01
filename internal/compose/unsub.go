package compose

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/emersion/go-message/mail"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/discover"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
)

// UnsubFor also uses a link from the text of an open mail.
func UnsubFor(item *core.Item, body *mailbox.Body) *core.Unsub {
	if item.Unsub != nil || body.Unsub == "" || item.Warn != "" || item.Fake {
		return item.Unsub
	}
	msg := *item.Msg
	msg.Unsub, msg.UnsubPost = "<"+body.Unsub+">", false
	return core.UnsubOf(&msg, item.Group)
}

// Leave is one sender in the unsubscribe list.
type Leave struct {
	ID     int64                `json:"id"` // the mail that holds the link
	Kind   string               `json:"kind"`
	Name   string               `json:"name"`
	Sender string               `json:"sender"`
	Real   string               `json:"real,omitempty"`
	Inbox  map[int64]int        `json:"inbox"`
	Spam   map[int64]int        `json:"spam"`
	Unsub  *core.Unsub          `json:"unsub"`
	Mail   *core.Item           `json:"mail"`  // the last mail
	Mails  map[int64]*core.Item `json:"mails"` // the last mail of each account
	Still  bool                 `json:"still"` // writes, although you left
	// IDs are the mails to archive or delete at once: no protected or starred mail.
	IDs map[int64][]int64 `json:"ids"`
}

// A sender has this time to stop. After that, it comes back to the list.
const leaveTime = 3 * 24 * 3600

// Unsubscribable lists the senders that you can leave and did not leave yet.
func (c *Composer) Unsubscribable() ([]*Leave, error) {
	index, err := c.Indexed()
	if err != nil {
		return nil, err
	}
	done, doneErr := c.Store.Unsubs()
	policy, policyErr := c.Store.Policy()
	if err := errors.Join(doneErr, policyErr); err != nil {
		return nil, err
	}
	bySender := map[string]*Leave{}
	out := []*Leave{}
	for _, item := range index.Items {
		if item.Group == groups.Suspicious {
			continue
		}
		key := item.Msg.Kind + "\n" + item.Addr
		if bySender[key] == nil {
			bySender[key] = &Leave{Kind: item.Msg.Kind, Name: item.Name, Sender: item.Addr, Real: item.Real, Inbox: map[int64]int{}, Spam: map[int64]int{}, IDs: map[int64][]int64{}, Mails: map[int64]*core.Item{}}
			out = append(out, bySender[key])
		}
		bySender[key].add(item, policy)
	}
	out = slices.DeleteFunc(out, func(leave *Leave) bool {
		leftAt, left := done[leave.Kind+"\n"+leave.Sender]
		leave.Still = left && leave.Mail.Date > leftAt+leaveTime
		return leave.Unsub == nil || left && !leave.Still
	})
	slices.SortStableFunc(out, func(first, second *Leave) int {
		if first.Unsub.Risky != second.Unsub.Risky {
			if second.Unsub.Risky {
				return -1
			}
			return 1
		}
		return cmp.Compare(second.size(), first.size())
	})
	return out, nil
}

func (l *Leave) add(item *core.Item, policy classify.Policy) {
	if item.Unsub != nil && (l.Unsub == nil || l.Unsub.Risky && !item.Unsub.Risky) {
		l.Unsub, l.ID = item.Unsub, item.ID
	}
	if item.Group != groups.Protected && !item.Flagged && policy.Locked(item.Msg) == "" {
		l.IDs[item.Account] = append(l.IDs[item.Account], item.ID)
	}
	if l.Mail == nil || item.Date > l.Mail.Date {
		l.Mail = item
	}
	if last := l.Mails[item.Account]; last == nil || item.Date > last.Date {
		l.Mails[item.Account] = item
	}
	if item.Group == groups.Spam {
		l.Spam[item.Account]++
	} else {
		l.Inbox[item.Account]++
	}
}

func (l *Leave) size() (total int) {
	for _, number := range l.Inbox {
		total += number
	}
	for _, number := range l.Spam {
		total += number
	}
	return total
}

// Unsubscribe leaves the sender of one mail. For a link, the browser opened it
// already, so this only remembers it. The target always comes from the mail.
func (c *Composer) Unsubscribe(id int64, risk bool) error {
	item, body, err := c.Read(id)
	if err != nil {
		return err
	}
	unsub := UnsubFor(item, body)
	if unsub == nil {
		return errors.New("This mail has no unsubscribe link")
	}
	if unsub.Risky && !risk {
		return errors.New("This sender is not verified")
	}
	switch unsub.Method {
	case "post":
		err = oneClick(unsub.Target, c.Insecure)
	case "mail":
		err = c.leaveByMail(item.Account, unsub.Target)
	}
	if err != nil {
		return err
	}
	defer c.Rev.Add(1)
	return c.Store.AddUnsub(item.Msg.Kind, item.Addr)
}

func (c *Composer) leaveByMail(acct int64, target string) error {
	link, err := url.Parse(target)
	if err != nil {
		return err
	}
	addr, err := url.PathUnescape(link.Opaque)
	if err != nil {
		return err
	}
	to, err := mail.ParseAddress(addr) // one address only
	if err != nil {
		return errors.New("The unsubscribe address is not valid")
	}
	account, err := c.Account(acct)
	if err != nil {
		return err
	}
	account = Sending(account)
	if account.FromAddr == "" {
		return errors.New("Set your address in Accounts first")
	}
	message := &mailbox.Mail{From: &mail.Address{Address: account.FromAddr}, To: []*mail.Address{to}, Subject: "unsubscribe", Text: "unsubscribe", Plain: true}
	// mailto uses %20 for spaces, and a plus sign is a plus sign.
	values, _ := url.ParseQuery(strings.ReplaceAll(link.RawQuery, "+", "%2B"))
	for key, list := range values {
		switch strings.ToLower(key) {
		case "subject":
			message.Subject = list[0]
		case "body":
			message.Text = list[0]
		}
	}
	_, err = c.send(account, message)
	return err
}

// oneClick sends the RFC 8058 request: no cookies, no redirects, and never to
// a private address, because the mail chooses the target.
func oneClick(target string, local bool) error {
	client := discover.PublicClient(local)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(context.Background(), "POST", target, strings.NewReader("List-Unsubscribe=One-Click"))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Unsubscribe failed: %w", err)
	}
	res.Body.Close()
	if res.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("Unsubscribe failed: the server said %s", res.Status)
	}
	return nil
}
