package web

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"

	"github.com/403-html/sheaf/internal/app"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/update"
)

// Desk is what the computer does for the page in its own window. A window cannot open tabs or save files itself.
type Desk struct {
	Open     func(url string)       // shows a page in the browser
	Start    func() bool            // nil: this program cannot start with the computer
	SetStart func(isOn bool) error  // starts Sheaf with the computer, or not
	Folder   func() (string, error) // for files that the user saves
	Ready    func()                 // the page in the window has its first data
	News     func(count int)        // new mails since the user looked at the window; 0: the user looks now
	Given    func() string          // a .sheaf file that the user opened in the system, one time
	Tell     func()                 // the page must read the state again
	// Update looks for new versions of Sheaf. nil: this program does not.
	Update     *update.Keeper
	UpdatePage string // where the user gets a new version by hand
}

// renew does what a click on the update button asks for.
func (d *Desk) renew(engine *app.App, action string) (any, error) {
	if d.Update == nil {
		return nil, errors.New("Unknown setting")
	}
	switch state := d.Update.State(); {
	case action == "restart" && state.Step == update.Ready:
		engine.Flush() // mails that wait for their undo time go out first
		if err := d.Update.Engine.Restart(context.Background()); err != nil {
			log.Print("update: ", err)
			return nil, errors.New("Cannot start the new version. Sheaf stays as it is")
		}
	case action == "get" && state.ByHand:
		d.Open(d.UpdatePage)
	case action == "get":
		if err := d.Update.Get(context.Background()); err != nil {
			log.Print("update: ", err)
			return nil, errors.New("Cannot download the new version. Try again later")
		}
	}
	return d.Update.State(), nil
}

// windowCookie marks the page in the window. The same page in a browser does not have it.
const windowCookie = "sheaf_window"

func inWindow(r *http.Request) bool { _, err := r.Cookie(windowCookie); return err == nil }

// signer makes links that work without the cookie: a mail in the sandbox sends none.
type signer []byte

func (s signer) sign(kind, text string) string {
	hasher := hmac.New(sha256.New, s)
	fmt.Fprintf(hasher, "%s\n%s", kind, text)
	return hex.EncodeToString(hasher.Sum(nil))
}

func (s signer) ok(kind, text, sign string) bool {
	return hmac.Equal([]byte(s.sign(kind, text)), []byte(sign))
}

func outside(link string) bool {
	target, err := url.Parse(link)
	return err == nil && (target.Scheme == "https" || target.Scheme == "http") && target.Host != "" || err == nil && target.Scheme == "mailto"
}

// linksOut lets each link of a mail go through /go, which opens the browser. The title shows the real address.
func (s signer) linksOut(text string) string {
	out, tokens := strings.Builder{}, html.NewTokenizer(strings.NewReader(text))
	for tokens.Next() != html.ErrorToken {
		raw := string(tokens.Raw())
		token := tokens.Token()
		if (token.Type != html.StartTagToken && token.Type != html.SelfClosingTagToken) || token.Data != "a" && token.Data != "area" {
			out.WriteString(raw)
			continue
		}
		link, keep := "", []html.Attribute{}
		for _, attr := range token.Attr {
			switch attr.Key {
			case "href":
				link = cmp.Or(link, strings.TrimSpace(attr.Val))
			case "target", "title", "ping", "download":
			default:
				keep = append(keep, attr)
			}
		}
		if outside(link) {
			to := "/go?" + url.Values{"u": {link}, "k": {s.sign("go", link)}}.Encode()
			keep = append(keep, html.Attribute{Key: "href", Val: to}, html.Attribute{Key: "target", Val: "_self"}, html.Attribute{Key: "title", Val: link})
		}
		token.Attr = keep
		out.WriteString(token.String())
	}
	return out.String()
}

// goOut opens a signed link. The empty answer leaves the mail on the screen.
func (s signer) goOut(desk *Desk, w http.ResponseWriter, r *http.Request) {
	link := r.URL.Query().Get("u")
	if desk == nil || !outside(link) || !s.ok("go", link, r.URL.Query().Get("k")) {
		http.Error(w, "not available", http.StatusForbidden)
		return
	}
	desk.Open(link)
	w.WriteHeader(http.StatusNoContent)
}

// paper is a link to a page for the printer. It works for one minute.
func (s signer) paper(host, id, lang string, images bool) string {
	values := url.Values{"lang": {plainLang(lang)}, "until": {strconv.FormatInt(time.Now().Add(time.Minute).Unix(), 10)}}
	if images {
		values.Set("images", "1")
	}
	path := "/api/mail/" + id + "/print"
	return "http://" + host + path + "?" + values.Encode() + "&k=" + s.sign("print", path+"?"+values.Encode())
}

func (s signer) isPaper(r *http.Request) bool {
	values := r.URL.Query()
	key := values.Get("k")
	values.Del("k")
	until, err := strconv.ParseInt(values.Get("until"), 10, 64)
	return r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/print") && err == nil && time.Now().Unix() <= until && s.ok("print", r.URL.Path+"?"+values.Encode(), key)
}

const (
	maxName   = 150  // bytes of a file name
	maxCopies = 1000 // files with the same name
)

// saveFile writes an attachment with a safe name. It never writes over another file.
func saveFile(dir string, file mailbox.File) (string, error) {
	name := strings.Map(func(char rune) rune {
		if char < ' ' || strings.ContainsRune(`/\:*?"<>|`, char) {
			return '_'
		}
		return char
	}, file.Name)
	name = strings.Trim(name, ". ")
	for len(name) > maxName {
		name = strings.ToValidUTF8(name[len(name)-maxName:], "")
	}
	name = cmp.Or(name, "file")
	ext := filepath.Ext(name)
	for count := 1; count < maxCopies; count++ {
		try := name
		if count > 1 {
			try = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), count, ext)
		}
		out, err := os.OpenFile(filepath.Join(dir, try), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = out.Write(file.Data)
		return try, errors.Join(err, out.Close())
	}
	return "", errors.New("Cannot save the file")
}
