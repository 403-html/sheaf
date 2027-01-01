package mailbox

import (
	"cmp"
	"slices"
	"strings"

	"github.com/emersion/go-imap/v2"

	"github.com/403-html/sheaf/internal/classify"
)

// Related finds the mails that belong to a conversation, by the ids in their headers.
func (s *Session) Related(folder string, ids []string) ([]*classify.Msg, error) {
	byHeader := func(key, value string) imap.SearchCriteria {
		return imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: key, Value: value}}}
	}
	// The first id started the conversation, so all replies name it.
	criteria := byHeader("References", ids[0])
	criteria = imap.SearchCriteria{Or: [][2]imap.SearchCriteria{{criteria, byHeader("In-Reply-To", ids[0])}}}
	for _, id := range ids {
		criteria = imap.SearchCriteria{Or: [][2]imap.SearchCriteria{{criteria, byHeader("Message-ID", id)}}}
	}
	msgs, _, err := s.matching(folder, &criteria, 0, threadMails)
	return msgs, err
}

// Page reads the newest mails of a folder, after an optional search.
func (s *Session) Page(folder, query string, offset, limit int) (msgs []*classify.Msg, total int, err error) {
	criteria := &imap.SearchCriteria{}
	for _, word := range strings.Fields(query) {
		byHeader := func(key string) imap.SearchCriteria {
			return imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: key, Value: word}}}
		}
		criteria.Or = append(criteria.Or, [2]imap.SearchCriteria{byHeader("Subject"), {Or: [][2]imap.SearchCriteria{{byHeader("From"), byHeader("To")}}}})
	}
	return s.matching(folder, criteria, offset, limit)
}

// Contents searches the text of the mails, then all of each mail. head has only the extra mails.
func (s *Session) Contents(folder string, words []string) (validity uint32, body, head []uint32, err error) {
	s.step()
	selected, err := s.c.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return
	}
	if body, err = s.search(&imap.SearchCriteria{Body: words}); err != nil {
		return
	}
	head, err = s.search(&imap.SearchCriteria{Text: words})
	head = slices.DeleteFunc(head, func(uid uint32) bool { return slices.Contains(body, uid) })
	return selected.UIDValidity, body, head, err
}

func (s *Session) matching(folder string, criteria *imap.SearchCriteria, offset, limit int) (msgs []*classify.Msg, total int, err error) {
	s.step()
	selected, err := s.c.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return nil, 0, err
	}
	uids, err := s.search(criteria)
	if err != nil {
		return nil, 0, err
	}
	slices.Sort(uids)
	slices.Reverse(uids)
	page := uids[min(offset, len(uids)):min(offset+limit, len(uids))]
	if len(page) == 0 {
		return nil, len(uids), nil
	}
	msgs, err = s.Headers(&Box{Validity: selected.UIDValidity}, page)
	for _, msg := range msgs {
		msg.Folder = folder
	}
	slices.SortFunc(msgs, func(msg, sent *classify.Msg) int { return cmp.Compare(sent.UID, msg.UID) })
	return msgs, len(uids), err
}

func (s *Session) search(criteria *imap.SearchCriteria) ([]uint32, error) {
	s.step()
	found, err := s.c.UIDSearch(criteria, nil).Wait()
	if err != nil {
		return nil, err
	}
	var out []uint32
	for _, uid := range found.AllUIDs() {
		out = append(out, uint32(uid))
	}
	return out, nil
}

// Box is the content of the inbox at one moment.
type Box struct {
	Validity           uint32
	UIDs               []uint32
	All, Flagged, Seen map[uint32]bool
}

const Inbox = "INBOX"

// Folder opens a folder and lists its mails. It changes nothing.
func (s *Session) Folder(name string, readOnly bool) (*Box, error) {
	s.step()
	selected, err := s.c.Select(name, &imap.SelectOptions{ReadOnly: readOnly}).Wait()
	if err != nil {
		return nil, err
	}
	all, err := s.search(&imap.SearchCriteria{})
	if err != nil {
		return nil, err
	}
	starred, err := s.search(&imap.SearchCriteria{Flag: []imap.Flag{imap.FlagFlagged}})
	if err != nil {
		return nil, err
	}
	seen, err := s.search(&imap.SearchCriteria{Flag: []imap.Flag{imap.FlagSeen}})
	return &Box{selected.UIDValidity, all, toSet(all), toSet(starred), toSet(seen)}, err
}

func toSet(uids []uint32) map[uint32]bool {
	set := map[uint32]bool{}
	for _, uid := range uids {
		set[uid] = true
	}
	return set
}

func uidSet(uids []uint32) imap.UIDSet {
	var set imap.UIDSet
	for _, uid := range uids {
		set.AddNum(imap.UID(uid))
	}
	return set
}
