package app

import (
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/net/idna"

	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/mailbox"
)

// siteList is a public list of dangerous websites, one domain in each line.
// The whole list comes to this computer, so no link of a mail ever leaves it.
type siteList struct {
	name, url, file string
	soft            bool // people from the community keep it, and it is wrong more often
	age             time.Duration
}

// Official lists come first, because their warning is stronger.
var siteLists = []siteList{
	{"CERT Polska", "https://hole.cert.pl/domains/v2/domains.txt", "", false, 6 * time.Hour},
	{"165 Taiwan", "https://opdadm.moi.gov.tw/api/v1/no-auth/resource/api/dataset/29E8E643-88ED-4952-B21E-BD42A3B7108C/resource/B975A8B4-5A56-41E1-896B-857AE0586CC0/download", ".taiwan", false, 7 * 24 * time.Hour},
	{"PhishDestroy", "https://raw.githubusercontent.com/phishdestroy/destroylist/main/rootlist/formats/primary_active/domains.txt", ".phishdestroy", true, 24 * time.Hour},
}

const (
	sitesPref = "sites"
	sitesMin  = 1000 // fewer lines are an error page, not the list
)

type loaded struct {
	set        map[string]bool
	at         time.Time
	last, etag string // last is the error of the last download
}

type sites struct {
	load  sync.Mutex // one round of downloads at a time
	mu    sync.RWMutex
	lists [3]loaded // the same order as siteLists
	// File keeps the lists between starts. Empty means memory only.
	file string
	get  func(l siteList, etag string) ([]byte, string, error)
}

// errSame means that the saved list is still the newest.
var errSame = fmt.Errorf("status %d", http.StatusNotModified)

// Sites tells the page about the lists.
type Sites struct {
	On    bool       `json:"on"`
	Lists []SiteInfo `json:"lists"`
}

type SiteInfo struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	At    int64  `json:"at"`
	Error string `json:"error"`
}

// KeepSites sets the file of the lists. A demo gives a fixed list and no file.
func (a *App) KeepSites(file string, fixed ...string) {
	a.sites.file = file
	if len(fixed) > 0 {
		a.sites.get = func(l siteList, _ string) ([]byte, string, error) {
			if l.file != "" {
				return nil, "", nil
			}
			return []byte(strings.Join(fixed, "\n")), "", nil
		}
	}
}

func getSites(l siteList, etag string) ([]byte, string, error) {
	c := publicClient(false)
	c.Timeout = time.Minute
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("redirect refused") }
	req, err := http.NewRequest("GET", l.url, nil)
	if err != nil {
		return nil, "", err
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	res, err := c.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotModified {
		return nil, etag, errSame
	}
	if res.StatusCode != 200 {
		return nil, "", fmt.Errorf("status %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err == nil && len(parseSites(b)) < sitesMin {
		err = fmt.Errorf("status %d", res.StatusCode) // not a list
	}
	return b, res.Header.Get("ETag"), err
}

// parseSites takes the domains from a text list or from a CSV table.
func parseSites(b []byte) map[string]bool {
	set := map[string]bool{}
	for line := range strings.Lines(string(b)) {
		if strings.HasPrefix(line, "#") {
			continue
		}
		for _, d := range strings.FieldsFunc(line, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
			if d = strings.Trim(strings.ToLower(d), "."); strings.Contains(d, ".") && hostName.MatchString(d) {
				set[strings.Clone(d)] = true // a part of the file would keep all of it in memory
			}
		}
	}
	return set
}

func (a *App) sitesOn() bool {
	p, err := a.st.Prefs()
	return err == nil && p[sitesPref] == "1"
}

// SitesInfo is for the settings page.
func (a *App) SitesInfo() Sites {
	s := &a.sites
	i := Sites{On: a.sitesOn(), Lists: []SiteInfo{}}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for n, l := range s.lists {
		if len(l.set) > 0 || l.last != "" {
			x := SiteInfo{Name: siteLists[n].name, Count: len(l.set), Error: l.last}
			if !l.at.IsZero() {
				x.At = l.at.Unix()
			}
			i.Lists = append(i.Lists, x)
		}
	}
	return i
}

// SetSites switches the check. Off removes the lists from this computer.
func (a *App) SetSites(on bool) (Sites, error) {
	if err := a.st.SetPref(sitesPref, map[bool]string{true: "1", false: ""}[on]); err != nil {
		return Sites{}, err
	}
	if on {
		a.freshSites()
		return a.SitesInfo(), nil
	}
	s := &a.sites
	s.load.Lock()
	defer s.load.Unlock()
	s.mu.Lock()
	s.lists = [3]loaded{}
	s.mu.Unlock()
	var bad error
	for _, l := range siteLists {
		if s.file != "" {
			if err := os.Remove(s.file + l.file); err != nil && !errors.Is(err, os.ErrNotExist) {
				bad = err
			}
		}
	}
	return a.SitesInfo(), bad
}

// freshSites reads the saved lists, and downloads the old ones again.
func (a *App) freshSites() {
	s := &a.sites
	s.load.Lock()
	defer s.load.Unlock()
	if !a.sitesOn() {
		return
	}
	var all sync.WaitGroup
	for n := range siteLists {
		all.Go(func() { s.fresh(n) })
	}
	all.Wait()
}

func (s *sites) fresh(n int) {
	l, file := siteLists[n], ""
	if s.file != "" {
		file = s.file + l.file
	}
	s.mu.RLock()
	now := s.lists[n]
	s.mu.RUnlock()
	if now.set == nil && file != "" {
		if b, err := os.ReadFile(file); err == nil {
			if i, err := os.Stat(file); err == nil {
				now = loaded{set: parseSites(b), at: i.ModTime()}
				s.put(n, now)
			}
		}
	}
	if now.set != nil && time.Since(now.at) < l.age && now.last == "" {
		return
	}
	get := s.get
	if get == nil {
		get = getSites
	}
	b, etag, err := get(l, now.etag)
	at := time.Now()
	switch {
	case errors.Is(err, errSame):
		s.put(n, loaded{now.set, at, "", etag})
		if file != "" {
			os.Chtimes(file, at, at)
		}
	case err != nil: // the old list still helps
		now.last = err.Error()
		s.put(n, now)
	default:
		s.put(n, loaded{parseSites(b), at, "", etag})
		if file != "" && os.WriteFile(file+".new", b, 0o600) == nil {
			os.Rename(file+".new", file)
		}
	}
}

func (s *sites) put(n int, l loaded) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lists[n] = l
}

var linkHost = regexp.MustCompile(`(?i)https?:/{2,}([^\s/\\"'<>?#]+)`)

// hostsIn finds the sites of all links, also a link inside another link.
func hostsIn(text string) (out []string) {
	seen := map[string]bool{}
	text = html.UnescapeString(text)
	for range 3 {
		for _, m := range linkHost.FindAllStringSubmatch(text, -1) {
			h := strings.ToLower(m[1][strings.LastIndex(m[1], "@")+1:])
			if i := strings.LastIndex(h, ":"); i > 0 {
				if _, err := strconv.Atoi(h[i+1:]); err == nil {
					h = h[:i]
				}
			}
			h = strings.Trim(h, ".,;:!)]")
			if x, err := url.PathUnescape(h); err == nil {
				h = x
			}
			if x, err := idna.Lookup.ToASCII(h); err == nil {
				h = x
			}
			if !seen[h] {
				seen[h] = true
				out = append(out, h)
			}
		}
		next := encodedLink.Replace(text)
		if next == text {
			break
		}
		text = next
	}
	return out
}

// encodedLink opens a link that is the parameter of another link. Some are encoded twice.
var encodedLink = strings.NewReplacer("%25", "%", "%3A", ":", "%3a", ":", "%2F", "/", "%2f", "/", "%3F", "?", "%3f", "?", "%26", "&", "%23", "#")

// SiteHit is a site of a mail that is on a list.
type SiteHit struct {
	Host string `json:"host"`
	List string `json:"list"`
}

// BadSites finds the sites of a mail that are on a list: in links, or as sender.
// Bad is from an official list. Odd is only from a community list, so it needs care but no lock.
func (a *App) BadSites(it *Item, b *mailbox.Body) (bad, odd []SiteHit) {
	s := &a.sites
	s.mu.RLock()
	defer s.mu.RUnlock()
	bad, odd = []SiteHit{}, []SiteHit{}
	if !slices.ContainsFunc(s.lists[:], func(l loaded) bool { return len(l.set) > 0 }) {
		return
	}
	hosts := hostsIn(b.HTML + "\n" + b.Text)
	for _, addr := range append([]string{it.Addr, it.Real}, b.ReplyTo...) {
		if i := strings.LastIndex(addr, "@"); i >= 0 {
			if h := strings.ToLower(strings.Trim(addr[i+1:], "> ")); !slices.Contains(hosts, h) {
				hosts = append(hosts, h)
			}
		}
	}
	for _, h := range hosts {
		for n, l := range siteLists {
			if !s.lists[n].has(h) {
				continue
			}
			to := &bad
			if l.soft {
				to = &odd
			}
			if len(*to) < 5 {
				*to = append(*to, SiteHit{h, l.name})
			}
			break
		}
	}
	return
}

// A site under a listed site is also dangerous. The site above it is not.
func (l loaded) has(h string) bool {
	for d := h; strings.Contains(d, "."); _, d, _ = strings.Cut(d, ".") {
		if l.set[d] && !classify.Shared(d) {
			return true
		}
	}
	return false
}
