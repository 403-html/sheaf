package mailbox

import (
	"errors"
	"slices"
	"time"

	"github.com/emersion/go-imap/v2"
)

// ToInbox moves mails from the open folder to the inbox.
func (s *Session) ToInbox(uids []uint32, folder string) error {
	all, err := s.isAll(folder)
	if err != nil {
		return err
	}
	if !all {
		_, _, err = s.Transfer(uids, Inbox)
		return err
	}
	s.step()
	_, err = s.c.Copy(uidSet(uids), Inbox).Wait()
	return err
}

// Transfer moves mails out of the open folder and maps old to new UIDs.
// The library fallback for MOVE deletes mails even if the copy fails.
func (s *Session) Transfer(uids []uint32, folder string) (destValid uint32, dest map[uint32]uint32, err error) {
	if err := s.CanMove(); err != nil {
		return 0, nil, err
	}
	s.step()
	set := uidSet(uids)
	if s.c.Caps().Has(imap.CapMove) {
		moved, err := s.c.Move(set, folder).Wait()
		if err != nil {
			return 0, nil, err
		}
		return moved.UIDValidity, pair(moved.SourceUIDs, moved.DestUIDs), nil
	}
	result, err := s.c.Copy(set, folder).Wait()
	if err != nil {
		return 0, nil, err
	}
	// COPYUID proves which mails have a copy. Only those leave the inbox.
	dest = pair(result.SourceUIDs, result.DestUIDs)
	var copied []uint32
	for source := range dest {
		copied = append(copied, source)
	}
	if len(copied) == 0 {
		return 0, nil, errors.New("the server did not confirm the copy, so the mails stay in place")
	}
	set = uidSet(copied)
	if err := s.c.Store(set, &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close(); err != nil {
		return 0, nil, err
	}
	if err := s.c.UIDExpunge(set).Close(); err != nil {
		return 0, nil, err
	}
	return result.UIDValidity, dest, nil
}

func pair(src, dst imap.NumSet) map[uint32]uint32 {
	pairs := map[uint32]uint32{}
	uids, ok1 := src.(imap.UIDSet)
	target, ok2 := dst.(imap.UIDSet)
	if !ok1 || !ok2 {
		return pairs
	}
	from, ok1 := uids.Nums()
	into, ok2 := target.Nums()
	if ok1 && ok2 && len(from) == len(into) {
		for i := range from {
			pairs[uint32(from[i])] = uint32(into[i])
		}
	}
	return pairs
}

// Item is one archived mail to put back.
type Item struct {
	MessageID string
	Validity  uint32
	UID       uint32
}

func (s *Session) messageIDs(uids []uint32) (map[uint32]string, error) {
	out := map[uint32]string{}
	for chunk := range slices.Chunk(uids, Chunk) {
		msgs, err := s.Headers(&Box{}, chunk)
		if err != nil {
			return nil, err
		}
		for _, msg := range msgs {
			out[msg.UID] = msg.MessageID
		}
	}
	return out, nil
}

// find locates a mail by its exact Message-ID. Without an ID, nobody can tell which mail it is.
func (s *Session) find(id string) (uint32, error) {
	if id == "" {
		return 0, nil
	}
	uids, err := s.search(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: id}}})
	if err != nil || len(uids) == 0 {
		return 0, err
	}
	ids, err := s.messageIDs(uids)
	for _, uid := range uids {
		if ids[uid] == id {
			return uid, err
		}
	}
	return 0, err
}

// Restore puts mails back in the folder "to". It reports the result per item.
func (s *Session) Restore(folder, to string, items []Item) (ok []bool, err error) {
	ok = make([]bool, len(items))
	if err := s.CanMove(); err != nil {
		return ok, err
	}
	all, err := s.isAll(folder)
	if err != nil {
		return ok, err
	}
	places, uids, absent, err := s.locate(folder, items)
	if err != nil {
		return ok, err
	}
	for chunk := range slices.Chunk(uids, Chunk) {
		if all {
			// "All Mail" keeps every mail, so a copy only adds the inbox label.
			s.step()
			_, err = s.c.Copy(uidSet(chunk), to).Wait()
		} else {
			_, _, err = s.Transfer(chunk, to)
		}
		if err != nil {
			return ok, err
		}
		for _, uid := range chunk {
			ok[places[uid]] = true
		}
	}
	if len(absent) == 0 {
		return ok, nil
	}
	// A mail that the user already moved back counts as restored.
	s.step()
	if _, err = s.c.Select(to, &imap.SelectOptions{ReadOnly: true}).Wait(); err != nil {
		return ok, err
	}
	for _, i := range absent {
		uid, err := s.find(items[i].MessageID)
		if err != nil {
			return ok, err
		}
		ok[i] = uid != 0
	}
	return ok, nil
}

// locate finds the mails in a folder by their number, or by their id if the number is not right any more.
func (s *Session) locate(folder string, items []Item) (places map[uint32]int, uids []uint32, absent []int, err error) {
	s.step()
	box, err := s.c.Select(folder, nil).Wait()
	if err != nil {
		return nil, nil, nil, err
	}
	var known []uint32
	for _, item := range items {
		if item.UID != 0 && item.Validity == box.UIDValidity {
			known = append(known, item.UID)
		}
	}
	ids, err := s.messageIDs(known)
	if err != nil {
		return nil, nil, nil, err
	}
	places = map[uint32]int{}
	for i, item := range items {
		uid := item.UID
		if uid == 0 || item.Validity != box.UIDValidity || ids[uid] != item.MessageID {
			if uid, err = s.find(item.MessageID); err != nil {
				return nil, nil, nil, err
			}
		}
		if _, isTaken := places[uid]; uid == 0 || isTaken {
			absent = append(absent, i)
			continue
		}
		places[uid] = i
		uids = append(uids, uid)
	}
	return places, uids, absent, nil
}

// Drop moves one mail to the trash.
func (s *Session) Drop(folder string, validity, uid uint32) error {
	trash, err := s.TrashFolder()
	if err != nil {
		return err
	}
	if err := s.openFolder(folder, validity); err != nil {
		return err
	}
	_, _, err = s.Transfer([]uint32{uid}, trash)
	return err
}

// Save stores a mail in a folder. A draft also gets the draft flag. The UID is 0 if the server does not tell it.
func (s *Session) Save(folder string, raw []byte, draft bool) (validity, uid uint32, err error) {
	s.step()
	flags := []imap.Flag{imap.FlagSeen}
	if draft {
		flags = append(flags, imap.FlagDraft)
	}
	command := s.c.Append(folder, int64(len(raw)), &imap.AppendOptions{Flags: flags, Time: time.Now()})
	for part := range slices.Chunk(raw, sendStep) {
		s.step()
		if _, err := command.Write(part); err != nil {
			return 0, 0, err
		}
	}
	if err := command.Close(); err != nil {
		return 0, 0, err
	}
	saved, err := command.Wait()
	if err != nil || saved == nil {
		return 0, 0, err
	}
	return saved.UIDValidity, uint32(saved.UID), nil
}

// Locate finds a saved mail by its Message-ID, for servers that do not tell the UID.
func (s *Session) Locate(folder, id string) (validity, uid uint32, err error) {
	s.step()
	selected, err := s.c.Select(folder, nil).Wait()
	if err != nil {
		return 0, 0, err
	}
	uid, err = s.find(id)
	return selected.UIDValidity, uid, err
}
