package web

import (
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/mailbox"
)

func TestLinksOut(t *testing.T) {
	oneSigner := signer("key")
	got := oneSigner.linksOut(`<p>Hi &amp; <a href="https://shop.example/?a=1&amp;b=2" target="_top" title="bank">x</a> <a href="javascript:alert(1)">y</a> <a href="/api/state">z</a><img src="data:,1"></p>`)
	if strings.Count(got, `href="/go?`) != 1 || strings.Contains(got, "javascript") || strings.Contains(got, "/api/state") || strings.Contains(got, "_top") {
		t.Fatal(got)
	}
	if !strings.Contains(got, `title="https://shop.example/?a=1&amp;b=2"`) || !strings.HasPrefix(got, "<p>Hi &amp; ") || !strings.HasSuffix(got, `<img src="data:,1"></p>`) {
		t.Fatal(got)
	}
}

func TestGoOut(t *testing.T) {
	oneSigner, opened := signer("key"), ""
	desk := &Desk{Open: func(address string) { opened = address }}
	ask := func(link, key string) int {
		opened = ""
		answer := httptest.NewRecorder()
		oneSigner.goOut(desk, answer, httptest.NewRequest("GET", "/go?"+url.Values{"u": {link}, "k": {key}}.Encode(), nil))
		return answer.Code
	}
	good := "https://shop.example/"
	if ask(good, oneSigner.sign("go", good)) != 204 || opened != good {
		t.Fatal("a signed link must open", opened)
	}
	for _, test := range [][2]string{{good, ""}, {good, oneSigner.sign("print", good)}, {"https://evil.example/", oneSigner.sign("go", good)}, {"file:///etc/passwd", oneSigner.sign("go", "file:///etc/passwd")}, {"-x", oneSigner.sign("go", "-x")}} {
		if ask(test[0], test[1]) != 403 || opened != "" {
			t.Error("must not open", test[0])
		}
	}
}

func TestPaper(t *testing.T) {
	oneSigner := signer("key")
	link := oneSigner.paper("127.0.0.1:1", "7", "en", true)
	if !oneSigner.isPaper(httptest.NewRequest("GET", link, nil)) {
		t.Fatal("must work", link)
	}
	for _, bad := range []string{strings.Replace(link, "/7/", "/8/", 1), strings.Replace(link, "until=", "until=9", 1), strings.Replace(link, "/print", "/html", 1), strings.Replace(link, "images=1", "images=2", 1)} {
		if oneSigner.isPaper(httptest.NewRequest("GET", bad, nil)) {
			t.Error("must not work", bad)
		}
	}
	if oneSigner.isPaper(httptest.NewRequest("POST", link, nil)) {
		t.Error("only GET")
	}
}

func TestSaveFile(t *testing.T) {
	dir := t.TempDir()
	for _, test := range [][2]string{{"a.pdf", "a.pdf"}, {"a.pdf", "a (2).pdf"}, {"../../x", "_.._x"}, {"..", "file"}, {`C:\a|b.txt`, "C__a_b.txt"}, {".profile", "profile"}} {
		got, err := saveFile(dir, mailbox.File{Name: test[0], Data: []byte("1")})
		if err != nil || got != test[1] {
			t.Errorf("%q: %q, %v", test[0], got, err)
		}
		if _, err := os.Stat(filepath.Join(dir, test[1])); err != nil {
			t.Error(err)
		}
	}
}

func TestLinkKeepsItsLook(t *testing.T) {
	if got := signer("key").linksOut(`<a href="https://x.example/" class="big" ping="https://spy.example/" download>x</a>`); !strings.Contains(got, `class="big"`) || strings.Contains(got, "spy") || strings.Contains(got, "download") {
		t.Error(got)
	}
}

func TestSaveLongName(t *testing.T) {
	dir := t.TempDir()
	got, err := saveFile(dir, mailbox.File{Name: strings.Repeat("ł", 200) + ".pdf"})
	if err != nil || len(got) > maxName || !strings.HasSuffix(got, "ł.pdf") || strings.Trim(got, "ł") != ".pdf" {
		t.Error(got, err)
	}
}

func TestSaveWithoutFreeName(t *testing.T) {
	dir := t.TempDir()
	for count := 1; count < maxCopies; count++ {
		if _, err := saveFile(dir, mailbox.File{Name: "a.txt"}); err != nil {
			t.Fatal(count, err)
		}
	}
	if got, err := saveFile(dir, mailbox.File{Name: "a.txt"}); err == nil {
		t.Error("one more", got)
	}
}

func TestPrintText(t *testing.T) {
	answer := httptest.NewRecorder()
	printPage(answer, &core.Item{Subject: "Hi", Addr: "a@x.example"}, &mailbox.Body{Text: "1 < 2\n  next"}, "en", false)
	if text := answer.Body.String(); !strings.Contains(text, "<div class=\"sheaf-text\">1 &lt; 2\n  next</div>") {
		t.Error(text)
	}
}
