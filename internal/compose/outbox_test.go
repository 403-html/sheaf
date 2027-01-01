package compose

import (
	"errors"
	"testing"
)

// The page can close while the sending fails. Then one side must keep the mail, and only one.
func TestLastOneKeepsTheMail(t *testing.T) {
	failed := errors.New("no connection")
	type step func(*outbox, *waiting)
	finish := func(err error) step { return func(box *outbox, entry *waiting) { box.finish(1, entry, nil, err) } }
	leave := func(box *outbox, entry *waiting) { box.leave(1, entry) }
	save := func(box *outbox, entry *waiting) {
		if err := box.save(entry); err != nil {
			t.Error(err)
		}
	}
	for name, test := range map[string]struct {
		watched bool
		steps   []step
		want    int
	}{
		"the page is there":               {true, []step{finish(failed)}, 0},
		"no page":                         {false, []step{finish(failed)}, 1},
		"the page closes, then it fails":  {true, []step{leave, finish(failed)}, 1},
		"it fails, then the page closes":  {true, []step{finish(failed), leave}, 1},
		"it is sent, the page closes":     {true, []step{finish(nil), leave}, 0},
		"the program ends first":          {true, []step{save}, 1},
		"the program ends, then it fails": {false, []step{save, finish(failed)}, 1},
		"it fails, then two sides end it": {false, []step{finish(failed), leave}, 1},
		"it is sent, the program ends":    {true, []step{finish(nil), save}, 0},
		"the program ends after the end":  {false, []step{finish(failed), save}, 1},
	} {
		kept := 0
		entry := &waiting{watched: test.watched, keep: func() { kept++ }, store: func() error { kept++; return nil }}
		box := &outbox{all: map[int64]*waiting{1: entry}}
		for _, step := range test.steps {
			step(box, entry)
		}
		if kept != test.want {
			t.Errorf("%s: kept %d times, want %d", name, kept, test.want)
		}
	}
}
