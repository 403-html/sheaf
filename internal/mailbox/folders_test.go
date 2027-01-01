package mailbox

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

var plainFolders = []string{`() "." INBOX`, `() "." Work`, `() "." Work.Old`}

const notAllowed = "NO not allowed"

func TestCreateFolder(t *testing.T) {
	for name, test := range map[string]struct {
		answers      map[string]string
		parent, leaf string
		want         string
		isBad        bool
	}{
		"in the top":        {nil, "", "Bank", "Bank", false},
		"in another folder": {nil, "Work", "Bank", "Work.Bank", false},
		// Some servers allow new folders only below INBOX.
		"only below the inbox": {map[string]string{`CREATE "Bank"`: notAllowed, `CREATE Bank`: notAllowed}, "", "Bank", "INBOX.Bank", false},
		"never":                {map[string]string{"CREATE": notAllowed}, "", "Bank", "", true},
		"never in a folder":    {map[string]string{"CREATE": notAllowed}, "Work", "Bank", "", true},
		"a taken name":         {nil, "", "work", "", true},
		"a name with a sign":   {nil, "", "a.b", "", true},
	} {
		t.Run(name, func(t *testing.T) {
			server := &script{folders: plainFolders, answers: test.answers}
			got, err := server.open(t).CreateFolder(test.parent, test.leaf)
			if got != test.want || (err != nil) != test.isBad {
				t.Errorf("got %q, %v", got, err)
			}
			if test.isBad && server.heard("SUBSCRIBE") {
				t.Error("a folder that is not there has a subscription")
			}
		})
	}
}

func TestRecreate(t *testing.T) {
	server := &script{folders: plainFolders, answers: map[string]string{"CREATE Gone": "OK done", "CREATE Bad": notAllowed, `CREATE "Bad"`: notAllowed}}
	session := server.open(t)
	if err := session.Recreate("Work"); err != nil || server.heard("CREATE") {
		t.Error("a folder that is there stays", err)
	}
	if err := session.Recreate("Gone"); err != nil {
		t.Error(err)
	}
	if err := session.Recreate("Bad"); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Error("no reason:", err)
	}
}

func TestRemoveFolder(t *testing.T) {
	for name, test := range map[string]struct {
		answers map[string]string
		folder  string
		want    error
	}{
		"empty":                {nil, "Work.Old", nil},
		"with a folder inside": {nil, "Work", ErrFolderParent},
		"with mail":            {map[string]string{"EXAMINE": "1 EXISTS\nOK done"}, "Work.Old", ErrFolderFull},
		"of the provider":      {map[string]string{"DELETE": notAllowed}, "Work.Old", ErrFolderOwn},
	} {
		t.Run(name, func(t *testing.T) {
			server := &script{folders: plainFolders, answers: test.answers}
			if err := server.open(t).RemoveFolder(test.folder); !errors.Is(err, test.want) {
				t.Errorf("got %v, want %v", err, test.want)
			}
			if isAsked := server.heard("DELETE"); isAsked != (test.want == nil || errors.Is(test.want, ErrFolderOwn)) {
				t.Error("the server got a delete:", isAsked)
			}
		})
	}
	for _, start := range []string{"EXAMINE Work", "DELETE"} {
		server := &script{folders: plainFolders, answers: map[string]string{start: "BAD broken", strings.Replace(start, "Work", `"Work`, 1): "BAD broken"}}
		if err := server.open(t).RemoveFolder("Work.Old"); err == nil || errors.Is(err, ErrFolderOwn) {
			t.Errorf("%s: got %v", start, err)
		}
	}
}

// The mark of the server wins over the name, in each language.
func TestFindArchive(t *testing.T) {
	for name, test := range map[string]struct {
		folders []string
		choice  string
		want    string
		isBad   bool
	}{
		"by the mark":      {[]string{`() "/" Archive`, `(\Archive) "/" Box`}, "", "Box", false},
		"all mail":         {[]string{`(\All) "/" Everything`}, "", "Everything", false},
		"by the name":      {[]string{`() "/" INBOX`, `() "/" Old/Archiwum`}, "", "Old/Archiwum", false},
		"not for mail":     {[]string{`(\Noselect) "/" Archive`}, "", "", false},
		"none":             {plainFolders, "", "", false},
		"the choice":       {[]string{`(\Archive) "/" Box`, `() "/" Mine`}, "Mine", "Mine", false},
		"a choice is gone": {[]string{`(\Archive) "/" Box`}, "Mine", "", true},
	} {
		t.Run(name, func(t *testing.T) {
			server := &script{caps: "SPECIAL-USE LIST-EXTENDED", folders: test.folders}
			got, err := server.open(t).FindArchive(test.choice)
			if got != test.want || (err != nil) != test.isBad {
				t.Errorf("got %q, %v", got, err)
			}
			if !server.heard(`LIST "" "*" RETURN (SPECIAL-USE)`) {
				t.Error("the marks are not asked:", server.said)
			}
		})
	}
}

func TestArchiveIsCreated(t *testing.T) {
	for name, test := range map[string]struct {
		folders []string
		refuse  string
		want    string
		isBad   bool
	}{
		"in the top":              {plainFolders, "-", "Archive", false},
		"below the inbox":         {plainFolders, "CREATE Archive", "INBOX.Archive", false},
		"below, with its sign":    {[]string{`() "/" INBOX`}, "CREATE Archive", "INBOX/Archive", false},
		"a server without a sign": {[]string{`() NIL INBOX`}, "CREATE Archive", "INBOX.Archive", false},
		"never":                   {plainFolders, "CREATE", "", true},
	} {
		t.Run(name, func(t *testing.T) {
			quoted := strings.Replace(test.refuse, "Archive", `"Archive"`, 1)
			server := &script{folders: test.folders, answers: map[string]string{test.refuse: notAllowed, quoted: notAllowed}}
			got, err := server.open(t).ArchiveFolder("")
			if got != test.want || (err != nil) != test.isBad {
				t.Errorf("got %q, %v", got, err)
			}
		})
	}
}

func TestSpamFolder(t *testing.T) {
	marked := []string{`() "/" INBOX`, `() "/" "Bulk Mail"`, `(\Junk) "/" Odd`, `() "/" Work`}
	for name, test := range map[string]struct {
		folders []string
		choice  string
		want    string
		isBad   bool
	}{
		"the mark wins":                  {marked, "", "Odd", false},
		"by the name":                    {marked[:2], "", "Bulk Mail", false},
		"the choice":                     {marked, "Work", "Work", false},
		"a move still works without one": {marked, "-", "Odd", false},
		"none":                           {marked[3:], "", "", true},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := (&script{folders: test.folders}).open(t).SpamFolder(test.choice)
			if got != test.want || (err != nil) != test.isBad {
				t.Errorf("got %q, %v", got, err)
			}
		})
	}
	if names, err := (&script{folders: marked}).open(t).SpamFolders("-"); err != nil || len(names) != 0 {
		t.Error("the user wants no spam folder:", names, err)
	}
}

func TestNoTrash(t *testing.T) {
	server := &script{folders: plainFolders, caps: "MOVE"}
	if err := server.open(t).Drop("Work", 1, 1); err == nil || server.heard("UID") {
		t.Error("a mail must stay without a trash folder:", err)
	}
}

func TestGmailLabelsAreNoFolders(t *testing.T) {
	for caps, want := range map[string][]string{"": {"Work", "Work.Old"}, string(GmailCap): nil} {
		got, err := (&script{caps: caps, folders: plainFolders}).open(t).Filed(nil)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%q: got %v, %v", caps, got, err)
		}
	}
}

func TestDelimWithoutFolders(t *testing.T) {
	if got, err := (&script{}).open(t).Delim(); got != "/" || err != nil {
		t.Error(got, err)
	}
}

func TestIsAll(t *testing.T) {
	session := (&script{folders: []string{`(\All) "/" All`, `() "/" Work`}}).open(t)
	for folder, want := range map[string]bool{"All": true, "Work": false, "Gone": false} {
		if got, err := session.isAll(folder); got != want || err != nil {
			t.Errorf("%s: got %v, %v", folder, got, err)
		}
	}
}

func TestWatchEnds(t *testing.T) {
	if err := (&script{}).open(t).Watch(nil); !errors.Is(err, ErrNoWatch) {
		t.Error("a server that does not report new mail:", err)
	}
	_, session := mem(t)
	ended := make(chan error, 1)
	go func() { ended <- session.Watch(make(chan struct{})) }()
	for !session.watching.Load() && len(ended) == 0 {
		time.Sleep(time.Millisecond)
	}
	session.Cut()
	if err := <-ended; !errors.Is(err, ErrDropped) {
		t.Error("a lost connection:", err)
	}
}
