package sites

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
)

func TestBadSites(t *testing.T) {
	guard := &Guard{}
	guard.sites.put(0, loaded{set: parseSites([]byte("# https://good.example\nbad.example\nxn--bcher-kva.example\nshop.host.example\n<html>\ncom\n"))})
	for text, want := range map[string]string{
		`<a href="https://bad.example/x">`:                                         "bad.example",
		`see http://login.BAD.example.`:                                            "login.bad.example",
		`<a href="https://good.example/?u=https%3A%2F%2Fbad.example%2Fpay">`:       "bad.example",
		`<a href="https://good.example/?u=https%253A%252F%252Fbad.example%252Fa">`: "bad.example",
		`<a href="https&#58;//bad.example/">`:                                      "bad.example",
		`https://paypal.com@bad.example:8443/`:                                     "bad.example",
		`https://bücher.example/`:                                                  "xn--bcher-kva.example",
		`https://host.example/ https://notbad.example https://bad.example.org`:     "",
		`write to me about bad.example`:                                            "",
	} {
		hits, _ := guard.BadSites(&core.Item{Addr: "a@good.example"}, &mailbox.Body{HTML: text})
		var got []string
		for _, hit := range hits {
			got = append(got, hit.Host)
		}
		if want == "" && len(got) > 0 || want != "" && !slices.Equal(got, []string{want}) {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
	if got, _ := guard.BadSites(&core.Item{Addr: "a@mail.bad.example"}, &mailbox.Body{}); len(got) != 1 {
		t.Error("the sender counts too:", got)
	}
}

func TestSiteLists(t *testing.T) {
	guard := &Guard{}
	guard.sites.put(0, loaded{set: parseSites([]byte("both.example"))})
	guard.sites.put(1, loaded{set: parseSites([]byte("\ufeffmonth,domain,kind\n11412,Taiwan.example,電子商務\n"))})
	guard.sites.put(2, loaded{set: parseSites([]byte("both.example\nodd.example"))})
	bad, odd := guard.BadSites(&core.Item{Addr: "a@odd.example"}, &mailbox.Body{HTML: "https://both.example https://www.taiwan.example https://odd.example"})
	if !slices.Equal(bad, []SiteHit{{"both.example", "CERT Polska"}, {"www.taiwan.example", "165 Taiwan"}}) {
		t.Error("official:", bad)
	}
	if !slices.Equal(odd, []SiteHit{{"odd.example", "PhishDestroy"}}) {
		t.Error("community:", odd)
	}
}

func TestSitesFile(t *testing.T) {
	storage, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { storage.Close() })
	guard := &Guard{Core: core.New(storage, nil, false)}
	dir, fail := t.TempDir(), false
	var calls atomic.Int32
	guard.sites.file = filepath.Join(dir, "sites.txt")
	guard.sites.get = func(list siteList, _ string) ([]byte, string, error) {
		if calls.Add(1); fail && list.soft {
			return nil, "", errors.New("no network")
		}
		return []byte("bad.example\n"), "x", nil
	}
	if guard.RefreshSites(); calls.Load() != 0 {
		t.Fatal("a download without the switch")
	}
	if i, err := guard.SetSites(true); err != nil || !i.On || len(i.Lists) != 3 || i.Lists[2].Count != 1 || calls.Load() != 3 {
		t.Fatal(i, err, calls.Load())
	}
	if guard.RefreshSites(); calls.Load() != 3 {
		t.Error("a new list needs no download")
	}
	guard.sites.lists[0].at, guard.sites.lists[2].at, fail = time.Now().Add(-7*time.Hour), time.Now().Add(-25*time.Hour), true
	if guard.RefreshSites(); calls.Load() != 5 || guard.SitesInfo().Lists[2].Count != 1 || guard.SitesInfo().Lists[2].Error == "" || guard.SitesInfo().Lists[0].Error != "" {
		t.Error("the old list must stay after an error:", guard.SitesInfo())
	}
	if i, err := guard.SetSites(false); err != nil || i.On || len(i.Lists) != 0 {
		t.Error(i, err)
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
		t.Error("the files must go:", left, err)
	}
}
