package app

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/403-html/sheaf/internal/mailbox"
)

func TestBadSites(t *testing.T) {
	a := &App{}
	a.sites.put(0, loaded{set: parseSites([]byte("# https://good.example\nbad.example\nxn--bcher-kva.example\nshop.host.example\n<html>\ncom\n"))})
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
		hits, _ := a.BadSites(&Item{Addr: "a@good.example"}, &mailbox.Body{HTML: text})
		var got []string
		for _, h := range hits {
			got = append(got, h.Host)
		}
		if want == "" && len(got) > 0 || want != "" && !slices.Equal(got, []string{want}) {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
	if got, _ := a.BadSites(&Item{Addr: "a@mail.bad.example"}, &mailbox.Body{}); len(got) != 1 {
		t.Error("the sender counts too:", got)
	}
}

func TestSiteLists(t *testing.T) {
	a := &App{}
	a.sites.put(0, loaded{set: parseSites([]byte("both.example"))})
	a.sites.put(1, loaded{set: parseSites([]byte("\ufeffmonth,domain,kind\n11412,Taiwan.example,電子商務\n"))})
	a.sites.put(2, loaded{set: parseSites([]byte("both.example\nodd.example"))})
	bad, odd := a.BadSites(&Item{Addr: "a@odd.example"}, &mailbox.Body{HTML: "https://both.example https://www.taiwan.example https://odd.example"})
	if !slices.Equal(bad, []SiteHit{{"both.example", "CERT Polska"}, {"www.taiwan.example", "165 Taiwan"}}) {
		t.Error("official:", bad)
	}
	if !slices.Equal(odd, []SiteHit{{"odd.example", "PhishDestroy"}}) {
		t.Error("community:", odd)
	}
}

func TestSitesFile(t *testing.T) {
	e := setup(t)
	dir, fail := t.TempDir(), false
	var n atomic.Int32
	e.a.sites.file = filepath.Join(dir, "sites.txt")
	e.a.sites.get = func(l siteList, _ string) ([]byte, string, error) {
		if n.Add(1); fail && l.soft {
			return nil, "", errors.New("no network")
		}
		return []byte("bad.example\n"), "x", nil
	}
	if e.a.freshSites(); n.Load() != 0 {
		t.Fatal("a download without the switch")
	}
	if i, err := e.a.SetSites(true); err != nil || !i.On || len(i.Lists) != 3 || i.Lists[2].Count != 1 || n.Load() != 3 {
		t.Fatal(i, err, n.Load())
	}
	if e.a.freshSites(); n.Load() != 3 {
		t.Error("a new list needs no download")
	}
	e.a.sites.lists[0].at, e.a.sites.lists[2].at, fail = time.Now().Add(-7*time.Hour), time.Now().Add(-25*time.Hour), true
	if e.a.freshSites(); n.Load() != 5 || e.a.SitesInfo().Lists[2].Count != 1 || e.a.SitesInfo().Lists[2].Error == "" || e.a.SitesInfo().Lists[0].Error != "" {
		t.Error("the old list must stay after an error:", e.a.SitesInfo())
	}
	if i, err := e.a.SetSites(false); err != nil || i.On || len(i.Lists) != 0 {
		t.Error(i, err)
	}
	if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
		t.Error("the files must go:", left, err)
	}
}
