package sites

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/store"
)

func longList() string {
	var text strings.Builder
	for i := range sitesMin {
		fmt.Fprintf(&text, "bad%d.example\n", i)
	}
	return text.String()
}

func TestGetSites(t *testing.T) {
	long := longList()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/list":
			if r.Header.Get("If-None-Match") == "v1" {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", "v1")
			fmt.Fprint(w, long)
		case "/short":
			fmt.Fprint(w, "<html>Sorry, no list today</html>")
		case "/moved":
			http.Redirect(w, r, "/list", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	get := func(path, tag string) (string, string, error) {
		data, newTag, err := getSites(&http.Client{}, siteList{url: server.URL + path}, tag)
		return string(data), newTag, err
	}
	if data, tag, err := get("/list", ""); data != long || tag != "v1" || err != nil {
		t.Error(len(data), tag, err)
	}
	if _, tag, err := get("/list", "v1"); tag != "v1" || !errors.Is(err, errSame) {
		t.Error(tag, err)
	}
	for _, path := range []string{"/short", "/moved", "/none"} {
		if _, _, err := get(path, ""); err == nil {
			t.Error(path)
		}
	}
	if _, _, err := getSites(&http.Client{}, siteList{url: "http://x.example/\x7f"}, ""); err == nil {
		t.Error("a wrong address")
	}
}

// After a start, the saved lists are used. An old list that did not change is fresh again.
func TestSavedSites(t *testing.T) {
	storage, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { storage.Close() })
	if err := storage.SetPref(sitesPref, "1"); err != nil {
		t.Fatal(err)
	}
	file, old := filepath.Join(t.TempDir(), "sites.txt"), time.Now().Add(-30*24*time.Hour)
	if err := os.WriteFile(file, []byte("bad.example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	guard := &Guard{Core: core.New(storage, nil, false)}
	guard.KeepSites(file)
	asked := 0
	guard.sites.get = func(list siteList, _ string) ([]byte, string, error) {
		if list.file != "" {
			return nil, "", os.ErrNotExist
		}
		asked++
		return nil, "v1", errSame
	}
	if guard.RefreshSites(); asked != 0 || guard.SitesInfo().Lists[0].Count != 1 {
		t.Error("the saved list is new enough", asked, guard.SitesInfo())
	}
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}
	guard.sites.lists = [3]loaded{}
	guard.RefreshSites()
	info, err := os.Stat(file)
	if err != nil || asked != 1 || time.Since(info.ModTime()) > time.Hour || guard.SitesInfo().Lists[0].Count != 1 {
		t.Error("the same list counts as new", asked, info, err)
	}
	if got, err := guard.SetSites(false); err != nil || got.On {
		t.Error(got, err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("the list is still on the computer")
	}
	// A folder with this name cannot go.
	if err := os.MkdirAll(filepath.Join(file, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := guard.SetSites(false); err == nil {
		t.Error("the page must know that the list stays")
	}
	if got := guard.sites.saved(0, file); got.set != nil {
		t.Error("a folder is no list")
	}
}
