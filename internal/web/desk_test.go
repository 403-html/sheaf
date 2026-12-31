package web

import (
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/403-html/sheaf/internal/mailbox"
)

func TestLinksOut(t *testing.T) {
	s := signer("key")
	got := s.linksOut(`<p>Hi &amp; <a href="https://shop.example/?a=1&amp;b=2" target="_top" title="bank">x</a> <a href="javascript:alert(1)">y</a> <a href="/api/state">z</a><img src="data:,1"></p>`)
	if strings.Count(got, `href="/go?`) != 1 || strings.Contains(got, "javascript") || strings.Contains(got, "/api/state") || strings.Contains(got, "_top") {
		t.Fatal(got)
	}
	if !strings.Contains(got, `title="https://shop.example/?a=1&amp;b=2"`) || !strings.HasPrefix(got, "<p>Hi &amp; ") || !strings.HasSuffix(got, `<img src="data:,1"></p>`) {
		t.Fatal(got)
	}
}

func TestGoOut(t *testing.T) {
	s, opened := signer("key"), ""
	d := &Desk{Open: func(u string) { opened = u }}
	ask := func(link, key string) int {
		opened = ""
		w := httptest.NewRecorder()
		s.goOut(d, w, httptest.NewRequest("GET", "/go?"+url.Values{"u": {link}, "k": {key}}.Encode(), nil))
		return w.Code
	}
	good := "https://shop.example/"
	if ask(good, s.sign("go", good)) != 204 || opened != good {
		t.Fatal("a signed link must open", opened)
	}
	for _, c := range [][2]string{{good, ""}, {good, s.sign("print", good)}, {"https://evil.example/", s.sign("go", good)}, {"file:///etc/passwd", s.sign("go", "file:///etc/passwd")}, {"-x", s.sign("go", "-x")}} {
		if ask(c[0], c[1]) != 403 || opened != "" {
			t.Error("must not open", c[0])
		}
	}
}

func TestPaper(t *testing.T) {
	s := signer("key")
	link := s.paper("127.0.0.1:1", "7", "en", true)
	if !s.isPaper(httptest.NewRequest("GET", link, nil)) {
		t.Fatal("must work", link)
	}
	for _, bad := range []string{strings.Replace(link, "/7/", "/8/", 1), strings.Replace(link, "until=", "until=9", 1), strings.Replace(link, "/print", "/html", 1), strings.Replace(link, "images=1", "images=2", 1)} {
		if s.isPaper(httptest.NewRequest("GET", bad, nil)) {
			t.Error("must not work", bad)
		}
	}
	if s.isPaper(httptest.NewRequest("POST", link, nil)) {
		t.Error("only GET")
	}
}

func TestSaveFile(t *testing.T) {
	dir := t.TempDir()
	for _, c := range [][2]string{{"a.pdf", "a.pdf"}, {"a.pdf", "a (2).pdf"}, {"../../x", "_.._x"}, {"..", "file"}, {`C:\a|b.txt`, "C__a_b.txt"}, {".profile", "profile"}} {
		got, err := saveFile(dir, mailbox.File{Name: c[0], Data: []byte("1")})
		if err != nil || got != c[1] {
			t.Errorf("%q: %q, %v", c[0], got, err)
		}
		if _, err := os.Stat(filepath.Join(dir, c[1])); err != nil {
			t.Error(err)
		}
	}
}
