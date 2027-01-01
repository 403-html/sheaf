package mailbox

import (
	"errors"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
)

// soon makes a wait short for one test.
func soon(t *testing.T, wait *time.Duration) {
	t.Helper()
	old := *wait
	*wait = 50 * time.Millisecond
	t.Cleanup(func() { *wait = old })
}

// A server that says nothing must not hold Sheaf.
func TestSilentServer(t *testing.T) {
	soon(t, &aliveTime)
	soon(t, &byeTime)
	start := time.Now()
	if (&script{silent: "NOOP"}).open(t).Alive() {
		t.Error("no answer is no life")
	}
	(&script{silent: "LOGOUT"}).open(t).Close()
	if wait := time.Since(start); wait > 2*time.Second {
		t.Error("too slow", wait)
	}
}

func TestSilentStep(t *testing.T) {
	soon(t, &stepTimeout)
	session := (&script{silent: "LIST"}).open(t)
	done := make(chan error, 1)
	go func() { _, err := session.Folders(); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("no folders and no error")
		}
	case <-time.After(3 * time.Second):
		t.Error("it waits without end")
	}
}

func TestPair(t *testing.T) {
	uids, one := imap.UIDSetNum(1, 2), imap.UIDSetNum(7)
	if got := pair(uids, imap.UIDSetNum(5, 6)); len(got) != 2 || got[1] != 5 || got[2] != 6 {
		t.Error(got)
	}
	for _, other := range []imap.NumSet{nil, one, imap.SeqSetNum(5, 6)} {
		if got := pair(uids, other); len(got) != 0 {
			t.Error("these do not fit", other, got)
		}
	}
}

// The search of some servers also finds ids that only contain the text.
func TestFindOtherID(t *testing.T) {
	server := &script{answers: map[string]string{
		"UID SEARCH": "SEARCH 4\nOK done",
		"UID FETCH":  "1 FETCH (UID 4 BODY[HEADER.FIELDS (\"Message-ID\")] \"\")\nOK done",
	}}
	session := server.open(t)
	if _, err := session.Folder(Inbox, true); err != nil {
		t.Fatal(err)
	}
	if uid, err := session.find("one@x.example"); uid != 0 && !errors.Is(err, ErrGone) {
		t.Error("another mail", uid, err)
	}
}

func TestBrokenPart(t *testing.T) {
	raw := "Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nHello\r\n--b\r\nbroken header"
	if body := ParseBody([]byte(raw)); body.Text != "Hello" {
		t.Errorf("%+v", body)
	}
}

func TestSendLimit(t *testing.T) {
	if sendLimit(0) != sendTime || sendLimit(slowLine-1) != sendTime || sendLimit(30*slowLine) != sendTime+30*time.Second {
		t.Error("a second more for each part:", sendLimit(30*slowLine))
	}
}
