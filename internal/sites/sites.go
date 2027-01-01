package sites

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
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/discover"
	"github.com/403-html/sheaf/internal/mailbox"
)

const (
	maxList   = 64 << 20
	maxHits   = 5 // sites that a warning names
	sitesPref = "sites"
	sitesMin  = 1000 // fewer lines are an error page, not the list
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
	get  func(list siteList, etag string) ([]byte, string, error)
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
func (g *Guard) KeepSites(file string, fixed ...string) {
	g.sites.file = file
	// uncovered: asks the real internet
	g.sites.get = func(list siteList, etag string) ([]byte, string, error) {
		return getSites(discover.PublicClient(false), list, etag)
	}
	if len(fixed) > 0 {
		g.sites.get = func(list siteList, _ string) ([]byte, string, error) {
			if list.file != "" {
				return nil, "", nil
			}
			return []byte(strings.Join(fixed, "\n")), "", nil
		}
	}
}

func getSites(client *http.Client, list siteList, etag string) ([]byte, string, error) {
	client.Timeout = time.Minute
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return errors.New("redirect refused") }
	req, err := http.NewRequest("GET", list.url, nil)
	if err != nil {
		return nil, "", err
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotModified {
		return nil, etag, errSame
	}
	if res.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("status %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxList))
	if err == nil && len(parseSites(data)) < sitesMin {
		err = fmt.Errorf("status %d", res.StatusCode) // not a list
	}
	return data, res.Header.Get("ETag"), err
}

// parseSites takes the domains from a text list or from a CSV table.
func parseSites(data []byte) map[string]bool {
	set := map[string]bool{}
	for line := range strings.Lines(string(data)) {
		if strings.HasPrefix(line, "#") {
			continue
		}
		for _, domain := range strings.FieldsFunc(line, func(char rune) bool { return char == ',' || unicode.IsSpace(char) }) {
			if domain = strings.Trim(strings.ToLower(domain), "."); strings.Contains(domain, ".") && discover.HostName.MatchString(domain) {
				set[strings.Clone(domain)] = true // a part of the file would keep all of it in memory
			}
		}
	}
	return set
}

func (g *Guard) sitesOn() bool {
	prefs, err := g.Store.Prefs()
	return err == nil && prefs[sitesPref] == "1"
}

// SitesInfo is for the settings page.
func (g *Guard) SitesInfo() Sites {
	sites := &g.sites
	i := Sites{On: g.sitesOn(), Lists: []SiteInfo{}}
	sites.mu.RLock()
	defer sites.mu.RUnlock()
	for index, list := range sites.lists {
		if len(list.set) > 0 || list.last != "" {
			info := SiteInfo{Name: siteLists[index].name, Count: len(list.set), Error: list.last}
			if !list.at.IsZero() {
				info.At = list.at.Unix()
			}
			i.Lists = append(i.Lists, info)
		}
	}
	return i
}

// SetSites switches the check. Off removes the lists from this computer.
func (g *Guard) SetSites(isOn bool) (Sites, error) {
	if err := g.Store.SetPref(sitesPref, map[bool]string{true: "1", false: ""}[isOn]); err != nil {
		return Sites{}, err
	}
	if isOn {
		g.RefreshSites()
		return g.SitesInfo(), nil
	}
	sites := &g.sites
	sites.load.Lock()
	defer sites.load.Unlock()
	sites.mu.Lock()
	sites.lists = [3]loaded{}
	sites.mu.Unlock()
	var bad error
	for _, list := range siteLists {
		if sites.file != "" {
			if err := os.Remove(sites.file + list.file); err != nil && !errors.Is(err, os.ErrNotExist) {
				bad = err
			}
		}
	}
	return g.SitesInfo(), bad
}

// RefreshSites reads the saved lists, and downloads the old ones again.
func (g *Guard) RefreshSites() {
	sites := &g.sites
	sites.load.Lock()
	defer sites.load.Unlock()
	if !g.sitesOn() {
		return
	}
	var all sync.WaitGroup
	for index := range siteLists {
		all.Go(func() { sites.fresh(index) })
	}
	all.Wait()
}

func (s *sites) fresh(index int) {
	list, file := siteLists[index], ""
	if s.file != "" {
		file = s.file + list.file
	}
	now := s.saved(index, file)
	if now.set != nil && time.Since(now.at) < list.age && now.last == "" {
		return
	}
	text, etag, err := s.get(list, now.etag)
	started := time.Now()
	switch {
	case errors.Is(err, errSame):
		s.put(index, loaded{now.set, started, "", etag})
		if file != "" {
			_ = os.Chtimes(file, started, started) // else the next start asks again
		}
	case err != nil: // the old list still helps
		now.last = err.Error()
		s.put(index, now)
	default:
		s.put(index, loaded{parseSites(text), started, "", etag})
		if file != "" && os.WriteFile(file+".new", text, 0o600) == nil {
			_ = os.Rename(file+".new", file) // else the next start loads it again
		}
	}
}

// saved is the list in memory, or the one from the last start.
func (s *sites) saved(index int, file string) loaded {
	s.mu.RLock()
	now := s.lists[index]
	s.mu.RUnlock()
	if now.set != nil || file == "" {
		return now
	}
	info, err := os.Stat(file)
	if err != nil {
		return now
	}
	if data, err := os.ReadFile(file); err == nil {
		now = loaded{set: parseSites(data), at: info.ModTime()}
		s.put(index, now)
	}
	return now
}

func (s *sites) put(index int, list loaded) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lists[index] = list
}

var linkHost = regexp.MustCompile(`(?i)https?:/{2,}([^\s/\\"'<>?#]+)`)

// hostsIn finds the sites of all links, also a link inside another link.
func hostsIn(text string) (out []string) {
	seen := map[string]bool{}
	text = html.UnescapeString(text)
	for range 3 {
		for _, match := range linkHost.FindAllStringSubmatch(text, -1) {
			host := strings.ToLower(match[1][strings.LastIndex(match[1], "@")+1:])
			if i := strings.LastIndex(host, ":"); i > 0 {
				if _, err := strconv.Atoi(host[i+1:]); err == nil {
					host = host[:i]
				}
			}
			host = strings.Trim(host, ".,;:!)]")
			if decoded, err := url.PathUnescape(host); err == nil {
				host = decoded
			}
			if ascii, err := idna.Lookup.ToASCII(host); err == nil {
				host = ascii
			}
			if !seen[host] {
				seen[host] = true
				out = append(out, host)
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
func (g *Guard) BadSites(item *core.Item, body *mailbox.Body) (bad, odd []SiteHit) {
	sites := &g.sites
	sites.mu.RLock()
	defer sites.mu.RUnlock()
	bad, odd = []SiteHit{}, []SiteHit{}
	if !slices.ContainsFunc(sites.lists[:], func(list loaded) bool { return len(list.set) > 0 }) {
		return
	}
	hosts := hostsIn(body.HTML + "\n" + body.Text)
	for _, addr := range append([]string{item.Addr, item.Real}, body.ReplyTo...) {
		if i := strings.LastIndex(addr, "@"); i >= 0 {
			if host := strings.ToLower(strings.Trim(addr[i+1:], "> ")); !slices.Contains(hosts, host) {
				hosts = append(hosts, host)
			}
		}
	}
	for _, host := range hosts {
		for index, list := range siteLists {
			if !sites.lists[index].has(host) {
				continue
			}
			to := &bad
			if list.soft {
				to = &odd
			}
			if len(*to) < maxHits {
				*to = append(*to, SiteHit{host, list.name})
			}
			break
		}
	}
	return
}

// A site under a listed site is also dangerous. The site above it is not.
func (l loaded) has(host string) bool {
	for domain := host; strings.Contains(domain, "."); _, domain, _ = strings.Cut(domain, ".") {
		if l.set[domain] && !classify.Shared(domain) {
			return true
		}
	}
	return false
}
