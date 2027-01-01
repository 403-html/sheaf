package compose

import (
	"context"
	"errors"
	"slices"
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

func newWaiting() *waiting {
	return &waiting{now: make(chan struct{}), stop: make(chan struct{}), done: make(chan struct{})}
}

// The user can press "Undo" two times, but not after the mail left.
func TestStopSend(t *testing.T) {
	composer, entry, out := &Composer{}, newWaiting(), newWaiting()
	composer.out.all = map[int64]*waiting{1: entry, 2: out}
	composer.out.start(out)
	for _, id := range []int64{1, 1, 2, 3} {
		if got := composer.StopSend(id); got != (id == 1) {
			t.Error("only a waiting mail can stop", id, got)
		}
	}
	if composer.out.start(entry) || !composer.out.start(out) {
		t.Error("a stopped mail must not start")
	}
}

// The page closes in the same moment in which the sending fails. The text must be kept each time.
func TestPageClosesWithResult(t *testing.T) {
	ctx, leave := context.WithCancel(context.Background())
	leave()
	for range 50 {
		kept, entry, composer := 0, newWaiting(), &Composer{}
		entry.keep = func() { kept++ }
		entry.err, entry.finished = errors.New("no connection"), true
		close(entry.done)
		composer.out.all = map[int64]*waiting{1: entry}
		if _, err := composer.WaitSend(ctx, 1); err == nil || kept != 1 {
			t.Fatal(err, kept)
		}
	}
}

// Even a full disk and a dead server must not hold the end of the program.
func TestFlushEnds(t *testing.T) {
	composer, entry, stored := &Composer{}, newWaiting(), 0
	entry.store = func() error { stored++; return errors.New("the disk is full") }
	composer.out.all = map[int64]*waiting{1: entry}
	if composer.Flush(); stored != 1 {
		t.Error("the text was not saved", stored)
	}
}

func TestUnique(t *testing.T) {
	got := unique([]Contact{{"", "a@x.example"}, {"Ben", "b@x.example"}, {"Anna", "A@x.example"}, {"Benny", "b@x.example"}})
	if want := []Contact{{"Anna", "a@x.example"}, {"Ben", "b@x.example"}}; !slices.Equal(got, want) {
		t.Error(got)
	}
}
