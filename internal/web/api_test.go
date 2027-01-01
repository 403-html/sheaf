package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/403-html/sheaf/internal/app"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/store"
	"github.com/403-html/sheaf/internal/update"
)

type secrets struct{}

func (secrets) Get(string) (string, error) { return demo.Password, nil }
func (secrets) Set(string, string) error   { return nil }
func (secrets) Delete(string) error        { return nil }

// pageTest is a page with one account of made-up mail.
type pageTest struct {
	t      *testing.T
	base   string
	client *http.Client
	desk   *Desk
	mails  *demo.Server
	opened []string
}

const fileMail = "MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b1\r\n\r\n--b1\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p>Hi <a href=\"https://shop.example/a\">there</a></p>\r\n--b1\r\n" +
	"Content-Type: application/pdf\r\nContent-Disposition: attachment; filename=\"bill.pdf\"\r\n\r\nPDF\r\n--b1--\r\n"

func openPage(t *testing.T) *pageTest {
	t.Helper()
	mails, err := demo.Start()
	if err != nil {
		t.Fatal(err)
	}
	storage, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	page := &pageTest{t: t, mails: mails}
	page.desk = &Desk{Open: func(address string) { page.opened = append(page.opened, address) }}
	engine := app.New(storage, secrets{}, true)
	engine.KeepSites("", "shop.example") // the switch is off at the start
	server, err := New(engine, 0, "secret", true, page.desk)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = server.Serve() }()
	t.Cleanup(func() { server.Close(); storage.Close(); mails.Close() })
	jar, _ := cookiejar.New(nil)
	page.client = &http.Client{Jar: jar}
	page.base = strings.TrimSuffix(server.URL, "/?t=secret")
	account := &store.Account{Name: "work", Kind: "work", Host: "127.0.0.1", Port: mails.Port, Security: "tls", Username: "work"}
	if err := errors.Join(mails.AddUser("work"), storage.AddAccount(account)); err != nil {
		t.Fatal(err)
	}
	for _, mail := range []demo.Mail{
		{From: "Shop <bill@shop.example>", Subject: "Your bill", Body: fileMail},
		{From: "PayPal <service@paypa1.com>", Subject: "Your account is limited", Body: fileMail},
	} {
		if err := mails.Deliver("work", mail); err != nil {
			t.Fatal(err)
		}
	}
	return page
}

// login opens the link with the key. In the window, the link has one more word.
func (p *pageTest) login(more string) {
	p.t.Helper()
	if code, _, _ := p.ask("GET", "/?t=secret"+more, nil); code != http.StatusOK {
		p.t.Fatal("no page:", code)
	}
}

func (p *pageTest) ask(method, path string, body any, headers ...string) (code int, text string, header http.Header) {
	p.t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		p.t.Fatal(err)
	}
	request, err := http.NewRequest(method, p.base+path, bytes.NewReader(data))
	if err != nil {
		p.t.Fatal(err)
	}
	request.Header.Set("Origin", p.base)
	for i := 0; i < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
		if headers[i] == "Host" {
			request.Host = headers[i+1]
		}
	}
	answer, err := p.client.Do(request)
	if err != nil {
		p.t.Fatal(err)
	}
	defer answer.Body.Close()
	out, err := io.ReadAll(answer.Body)
	if err != nil {
		p.t.Fatal(err)
	}
	return answer.StatusCode, string(out), answer.Header
}

// want checks the code and a piece of the answer.
func (p *pageTest) want(method, path string, body any, code int, piece string) {
	p.t.Helper()
	if got, text, _ := p.ask(method, path, body); got != code || !strings.Contains(text, piece) {
		p.t.Errorf("%s %s: %d %.300s, want %d %q", method, path, got, text, code, piece)
	}
}

// ids returns the mails by subject after a scan.
func (p *pageTest) ids() map[string]int64 {
	p.t.Helper()
	p.want("POST", "/api/scan", nil, 200, `"errors":[]`)
	_, text, _ := p.ask("GET", "/api/mails?limit=100", nil)
	var found struct {
		Items []struct {
			ID      int64
			Subject string
		}
	}
	if err := json.Unmarshal([]byte(text), &found); err != nil {
		p.t.Fatal(err, text)
	}
	out := map[string]int64{}
	for _, item := range found.Items {
		out[item.Subject] = item.ID
	}
	return out
}

// Only the page with the key can use the app, and no other site can send it a request.
func TestOnlyTheOwnPage(t *testing.T) {
	page := openPage(t)
	page.want("GET", "/api/state", nil, 403, NoLink)
	page.want("GET", "/?t=wrong", nil, 403, NoLink)
	page.login("")
	page.want("GET", "/api/state", nil, 200, `"demo":true`)
	for _, test := range []struct {
		method, header, value, piece string
	}{
		{"GET", "Host", "evil.example", "wrong host"},
		{"POST", "Origin", "https://evil.example", "wrong origin"},
		{"POST", "Origin", "", "wrong origin"},
	} {
		if code, text, _ := page.ask(test.method, "/api/scan", nil, test.header, test.value); code != 403 || !strings.Contains(text, test.piece) {
			t.Error(test, code, text)
		}
	}
	page.want("POST", "/api/pref", "no object", 400, "bad request")
	page.want("GET", "/go?u=https://shop.example/", nil, 403, "not available")
	_, _, header := page.ask("GET", "/", nil)
	if policy := header.Get("Content-Security-Policy"); !strings.Contains(policy, "default-src 'none'; script-src 'self'") {
		t.Error(policy)
	}
}

// Each call of the page reaches the engine, and gives an answer or an error.
func TestCalls(t *testing.T) {
	page := openPage(t)
	page.login("")
	bill := page.ids()["Your bill"]
	type m = map[string]any
	for _, test := range []struct {
		path  string
		body  any // nil: a GET
		code  int
		piece string
	}{
		{"state", nil, 200, `"rows":[{`},
		{"news?since=x", nil, 200, "0"},
		{"mails?q=bill&limit=5", nil, 200, "Your bill"},
		{"inside?q=bill", nil, 200, `"items":`},
		{"folder?account=1&name=Nope", nil, 409, "error"},
		{"place", m{"Role": "sent"}, 200, `"items":`},
		{"queued", nil, 200, "0"},
		{"progress", nil, 200, `""`},
		{"visit", m{"Places": []string{"2@1"}, "Newest": 1}, 200, "true"},
		{fmt.Sprintf("mail/%d", bill), nil, 200, "bill.pdf"},
		{"mail/999", nil, 409, "error"},
		{fmt.Sprintf("mail/%d/source", bill), nil, 200, "[there](https://shop.example/a)"},
		{fmt.Sprintf("mail/%d/thread", bill), nil, 200, "["},
		{"preview", m{"Text": "**bold**"}, 200, "strong"},
		{"send/stop", m{"ID": 5}, 200, "false"},
		{"send/wait?id=5", nil, 200, `"note":""`},
		{"contacts", nil, 200, "["},
		{"draft/drop", m{"ID": 999}, 409, "error"},
		{"batch", m{"Steps": []m{}}, 409, "Unknown action"},
		{"flag", m{"IDs": []int64{bill}, "Seen": true, "On": true}, 200, "true"},
		{"read/all", m{"Group": 1}, 200, ""},
		{"decide", m{"Rev": -1}, 409, "The list changed"},
		{"log/count", m{"Days": 30}, 200, "0"},
		{"log/clean", m{"Days": 30}, 200, "0"},
		{"unsubs", nil, 200, "["},
		{"unsub", m{"ID": 999}, 409, "error"},
		{"group", m{"Sender": "bill@shop.example", "To": "Nope"}, 409, "error"},
		{"group", m{"Sender": "bill@shop.example", "Pattern": "your bill", "To": "Nope"}, 409, "error"},
		{"pattern/preview", m{"Sender": "bill@shop.example", "Pattern": "your bill"}, 200, `"`},
		{"pattern/make", m{"Sender": "bill@shop.example", "Pattern": "your bill", "Action": "nope"}, 409, "Unknown action"},
		{"sweep/preview", m{}, 200, `"count":0`},
		{"sweep/make", m{"field": "nope"}, 409, "error"},
		{"rule/make", m{}, 409, "error"},
		{"rule/edit/preview", m{"id": 999}, 409, "error"},
		{"rule/edit", m{"id": 999}, 409, "error"},
		{"rule/swap", m{}, 409, "error"},
		{"rule/all", m{"ID": 999}, 409, "error"},
		{"rule/remove", m{"IDs": []int64{999}}, 200, "true"},
		{"builtin", m{"Name": "Nope"}, 409, "error"},
		{"group/save", m{}, 409, "error"},
		{"group/remove", m{"Name": "Nope"}, 409, "error"},
		{"builtin/reset", m{"Name": ""}, 200, "true"},
		{"shelve", nil, 200, "{"},
		{"shelve", m{"Groups": []m{{"group": "Nope"}}}, 409, "error"},
		{"account/add", m{}, 409, "error"},
		{"account/1/folders", nil, 200, `"id":1`},
		{"account/9/folders", nil, 409, "error"},
		{"discover?address=nobody", nil, 409, "error"},
		{"account/name", m{"ID": 1, "Name": "Office"}, 200, "true"},
		{"account/folders", m{"id": 1, "archive": "Spam", "spam": []string{"Spam"}}, 409, "different folders"},
		{"account/sending", m{"id": 1}, 409, "error"},
		{"pref", m{"Name": "nope", "Value": "1"}, 409, "error"},
		{"sites", m{"On": false}, 200, `{`},
		{"import", m{"Data": "bm8="}, 409, "error"},
		{"window/news", m{"N": 3}, 200, "true"},
		{"window/given", m{}, 200, `""`},
		{"window/update", m{"Do": "get"}, 409, "Unknown setting"},
		{"window/start", m{"On": true}, 409, "Unknown setting"},
		{"window/open", m{"URL": "file:///etc/passwd"}, 409, "Cannot open this link"},
		{"window/open", m{"URL": "https://shop.example/"}, 200, "true"},
		{"account/remove", m{"ID": 1}, 200, "true"},
	} {
		method := "POST"
		if test.body == nil {
			method = "GET"
		}
		page.want(method, "/api/"+test.path, test.body, test.code, test.piece)
	}
	if !slices.Equal(page.opened, []string{"https://shop.example/"}) {
		t.Error(page.opened)
	}
	_, text, header := page.ask("GET", "/api/export", nil)
	if text == "" || !strings.Contains(header.Get("Content-Disposition"), ".sheaf") {
		t.Error("no export", header)
	}
}

// A link to a dangerous website closes a mail that looks fine.
func TestMailWithDangerousSiteIsClosed(t *testing.T) {
	page := openPage(t)
	page.login("")
	mail := fmt.Sprintf("/api/mail/%d", page.ids()["Your bill"])
	hasLinks := func() bool {
		_, text, header := page.ask("GET", mail+"/html", nil)
		return strings.Contains(text, "/go?") || strings.Contains(header.Get("Content-Security-Policy"), "allow-popups")
	}
	if !hasLinks() {
		t.Error("no links before the switch is on")
	}
	page.want("POST", "/api/sites", map[string]any{"On": true}, 200, `"count":1`)
	if hasLinks() {
		t.Error("the links still work")
	}
	page.want("GET", mail, nil, 200, `"host":"shop.example"`)
	page.want("GET", mail+"/file/0", nil, 403, "not available")
}

// A suspicious mail gives no file, no print, no links and no pictures of other servers.
func TestSuspiciousMailIsClosed(t *testing.T) {
	page := openPage(t)
	page.login("&window=1")
	dir := t.TempDir()
	page.desk.Folder = func() (string, error) { return dir, nil }
	ids := page.ids()
	good, bad := fmt.Sprintf("/api/mail/%d", ids["Your bill"]), fmt.Sprintf("/api/mail/%d", ids["Your account is limited"])
	save := func(path string) string { return strings.Replace(path, "/mail/", "/window/save/", 1) }
	paper := func(path string) string { return strings.Replace(path, "/mail/", "/window/print/", 1) }

	page.want("GET", good+"/file/0", nil, 200, "PDF")
	page.want("GET", good+"/print?lang=pl&images=1", nil, 200, "Your bill")
	page.want("POST", save(good)+"/0", nil, 200, "bill.pdf")
	page.want("POST", paper(good), nil, 200, "true")
	if len(page.opened) != 1 {
		t.Fatal("no page for the printer")
	}
	page.want("GET", strings.TrimPrefix(page.opened[0], page.base), nil, 200, "Your bill")
	if _, text, header := page.ask("GET", good+"/html?images=1", nil); !strings.Contains(text, "/go?") || !strings.Contains(header.Get("Content-Security-Policy"), "img-src data: https:") {
		t.Error(text, header)
	}

	for _, path := range []string{bad + "/file/0", bad + "/print", good + "/file/7", good + "/file/x"} {
		page.want("GET", path, nil, 403, "not available")
	}
	for _, path := range []string{save(bad) + "/0", save(good) + "/7", paper(bad)} {
		page.want("POST", path, nil, 403, "not available")
	}
	if _, text, header := page.ask("GET", bad+"/html?images=1", nil); strings.Contains(text, "/go?") || !strings.Contains(header.Get("Content-Security-Policy"), "img-src data:; form-action 'none'; frame-ancestors 'self'; sandbox") {
		t.Error(text, header)
	}
	for _, path := range []string{"GET /api/mail/999/file/0", "GET /api/mail/999/html", "GET /api/mail/999/print", "POST /api/window/save/999/0", "POST /api/window/print/999"} {
		method, address, _ := strings.Cut(path, " ")
		page.want(method, address, nil, 409, "error")
	}
	page.desk.Folder = func() (string, error) { return "", errors.New("no folder") }
	page.want("POST", save(good)+"/0", nil, 409, "no folder")
	page.want("POST", "/api/window/export", struct{}{}, 409, "no folder")
	page.desk.Folder = func() (string, error) { return dir, nil }
	page.want("POST", "/api/window/export", struct{}{}, 200, ".sheaf")
}

// The mail and its files come in parts. Too much, or a broken request, changes nothing.
func TestFormWithFiles(t *testing.T) {
	page := openPage(t)
	page.login("")
	send := func(path string, size int, mail string) (int, string) {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		file, err := form.CreateFormFile("file", "a.txt")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(make([]byte, size)); err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(form.WriteField("mail", mail), form.Close()); err != nil {
			t.Fatal(err)
		}
		request, err := http.NewRequest("POST", page.base+path, &body)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Origin", page.base)
		request.Header.Set("Content-Type", form.FormDataContentType())
		answer, err := page.client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer answer.Body.Close()
		text, _ := io.ReadAll(answer.Body)
		return answer.StatusCode, string(text)
	}
	if code, text := send("/api/send", 10, `{"account":1,"to":"nobody"}`); code != 409 {
		t.Error("a bad address:", code, text)
	}
	if code, text := send("/api/send", 10, `no JSON`); code != 400 {
		t.Error("a bad mail:", code, text)
	}
	if code, text := send("/api/draft/save", maxDraft+1, `{}`); code != 409 || !strings.Contains(text, "too big") {
		t.Error("a big file:", code, text)
	}
	page.want("POST", "/api/send", nil, 400, "bad request")
}

type updates struct{ err error }

func (u updates) Check(context.Context) (*updater.Release, error) {
	return &updater.Release{Version: "9.0.0"}, nil
}
func (u updates) DownloadAndInstall(context.Context) error { return u.err }
func (u updates) Restart(context.Context) error            { return u.err }

// The page in the window can also update Sheaf and start it with the computer.
func TestWindowCalls(t *testing.T) {
	page := openPage(t)
	ready, seen, isOn := 0, 0, false
	engine := &updates{errors.New("no connection")}
	page.desk.Ready = func() { ready++ }
	page.desk.News = func(count int) { seen = count }
	page.desk.Given = func() string { return "mine.sheaf" }
	page.desk.Start = func() bool { return isOn }
	page.desk.SetStart = func(on bool) error { isOn = on; return nil }
	page.desk.UpdatePage = "https://sheaf.example/new"
	page.desk.Update = update.NewKeeper(engine, "1.0.0", false, func() bool { return false }, func() {})
	page.login("&window=1")
	type m = map[string]any
	page.want("POST", "/api/window/start", m{"On": true}, 200, "true")
	page.want("GET", "/api/state", nil, 200, `"canStart":true,"start":true`)
	page.want("GET", "/api/state", nil, 200, `"now":"1.0.0"`)
	page.want("POST", "/api/window/news", m{"N": 3}, 200, "true")
	page.want("POST", "/api/window/given", m{}, 200, "mine.sheaf")
	if ready != 1 || seen != 3 {
		t.Error("ready", ready, "news", seen)
	}
	if err := page.desk.Update.Look(t.Context()); err != nil {
		t.Fatal(err)
	}
	page.want("POST", "/api/window/update", m{"Do": "get"}, 409, "Cannot download the new version")
	engine.err = nil
	page.want("POST", "/api/window/update", m{"Do": "get"}, 200, `"step":"ready"`)
	page.want("POST", "/api/window/update", m{"Do": "restart"}, 200, `"step":"ready"`)
	engine.err = errors.New("no start")
	page.want("POST", "/api/window/update", m{"Do": "restart"}, 409, "Cannot start the new version")
	page.desk.Update = update.NewKeeper(engine, "1.0.0", true, func() bool { return false }, func() {})
	page.want("POST", "/api/window/update", m{"Do": "get"}, 200, `"byHand":true`)
	if !slices.Equal(page.opened, []string{"https://sheaf.example/new"}) {
		t.Error(page.opened)
	}
}

func TestPlainLang(t *testing.T) {
	for text, want := range map[string]string{"pl": "pl", "en-GB": "en-GB", `"><script>`: "", "a-very-long-language": ""} {
		if got := plainLang(text); got != want {
			t.Errorf("%q: %q", text, got)
		}
	}
	if (signer("key")).ok("go", "a", url.QueryEscape("x")) {
		t.Error("a wrong key must not work")
	}
}
