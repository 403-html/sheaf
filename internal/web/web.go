// Package web serves the UI: to this computer only.
package web

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/403-html/sheaf/internal/app"
	"github.com/403-html/sheaf/internal/compose"
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/groups"
	"github.com/403-html/sheaf/internal/mailbox"
)

const (
	year       = 365 * 24 * 3600 // seconds
	maxPage    = 10_000          // mails in one answer
	maxDraft   = 32 << 20        // with its files, which are larger inside of a mail
	maxRequest = 4 << 20
	milli      = 1000
)

//go:embed static
var static embed.FS

type Server struct {
	URL string // holds the access token
	srv *http.Server
	ln  net.Listener
}

func (s *Server) Serve() error { return s.srv.Serve(s.ln) }
func (s *Server) Close() error { return s.srv.Close() }

// NoLink is the answer to a page without the key. It also shows that the app runs.
const NoLink = "Open Sheaf with the link from the terminal."

// New makes the local page. Only a browser with the token can use it.
func New(engine *app.App, port int, token string, demo bool, desk *Desk) (*Server, error) {
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, err
	}
	host := listener.Addr().String()
	cookie := "sheaf_" + host[len("127.0.0.1:"):]

	sign := signer(rand.Text())
	mux := routes(engine, demo, desk, sign)
	same := func(first, second string) bool { return subtle.ConstantTimeCompare([]byte(first), []byte(second)) == 1 }
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		safeHeaders(w)
		// The host check stops other sites that point their name at 127.0.0.1.
		if r.Host != host {
			http.Error(w, "wrong host", http.StatusForbidden)
			return
		}
		if text := r.URL.Query().Get("t"); r.Method == "GET" && r.URL.Path == "/" && same(text, token) {
			http.SetCookie(w, &http.Cookie{Name: cookie, Value: token, Path: "/", MaxAge: year, HttpOnly: true, SameSite: http.SameSiteStrictMode})
			if r.URL.Query().Has("window") {
				http.SetCookie(w, &http.Cookie{Name: windowCookie, Value: "1", Path: "/", MaxAge: year, HttpOnly: true, SameSite: http.SameSiteStrictMode})
			}
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/go" {
			sign.goOut(desk, w, r)
			return
		}
		if sign.isPaper(r) {
			mux.ServeHTTP(w, r)
			return
		}
		if known, err := r.Cookie(cookie); err != nil || !same(known.Value, token) {
			http.Error(w, NoLink, http.StatusForbidden)
			return
		}
		if r.Method != "GET" && r.Header.Get("Origin") != "http://"+host {
			http.Error(w, "wrong origin", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
	return &Server{"http://" + host + "/?t=" + token, &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}, listener}, nil
}

// Licenses is the text for the software inside Sheaf. tools/licenses writes it.
//
//go:embed licenses.txt
var Licenses string

func safeHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; font-src 'self'; frame-src 'self'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
}

// unsafe mail gets no links, no remote images and no file downloads.
func unsafe(item *core.Item) bool {
	return item.Group == groups.Suspicious || item.Group == groups.Spam || item.Warn != ""
}

// mailPage serves mail HTML in a sandbox: no scripts, no forms, no app access.
// Remote images load only on request, and never for suspicious mail.
func mailPage(w http.ResponseWriter, text string, suspicious, images bool) {
	img, sandbox := "data:", "sandbox allow-popups allow-popups-to-escape-sandbox"
	if images && !suspicious {
		img += " https:"
	}
	if suspicious {
		sandbox = "sandbox"
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src "+img+"; form-action 'none'; frame-ancestors 'self'; "+sandbox)
	w.Header().Set("X-DNS-Prefetch-Control", "off")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, `<!doctype html><base target="_blank"><style>:root{color-scheme:light;background:#fff}body{margin:20px;font:15px/1.5 system-ui,sans-serif;color:#1b1d22;overflow-wrap:anywhere}img{max-width:100%;height:auto}</style>`, text)
}

// printPage is one mail on paper. Only the script with the key of this answer runs, so a mail cannot run its own.
func printPage(w http.ResponseWriter, item *core.Item, body *mailbox.Body, lang string, images bool) {
	img, key, escape := "data:", rand.Text(), html.EscapeString
	if images {
		img += " https:"
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src "+img+"; script-src 'nonce-"+key+"'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'; sandbox allow-scripts allow-modals")
	w.Header().Set("X-DNS-Prefetch-Control", "off")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	from := item.Addr
	if item.Name != "" && !item.Mine && item.Name != item.Addr {
		from = item.Name + " <" + item.Addr + ">"
	}
	fmt.Fprintf(w, `<!doctype html><title>%s</title><style>:root{color-scheme:light;background:#fff}body{margin:20px;font:14px/1.5 system-ui,sans-serif;color:#1b1d22;overflow-wrap:anywhere}img{max-width:100%%;height:auto}.sheaf-head{border-bottom:1px solid #bbb;margin-bottom:16px;padding-bottom:12px}.sheaf-head h1{font-size:20px;margin:0 0 8px}.sheaf-text{white-space:pre-wrap}</style>`+
		`<script nonce="%s">addEventListener("load",()=>{const t=document.querySelector("time");try{t.textContent=new Date(%d).toLocaleString(%q||undefined,{dateStyle:"full",timeStyle:"short"})}catch{}print()})</script>`+
		`<div class="sheaf-head"><h1>%s</h1><div>%s</div>`, escape(item.Subject), key, item.Date*milli, plainLang(lang), escape(item.Subject), escape(from))
	for _, content := range []struct {
		sign string
		list []string
	}{{"\u2192", body.To}, {"Cc:", body.Cc}} {
		if len(content.list) > 0 {
			fmt.Fprintf(w, `<div>%s %s</div>`, content.sign, escape(strings.Join(content.list, ", ")))
		}
	}
	fmt.Fprintf(w, `<div><time>%s</time></div>`, time.Unix(item.Date, 0).Format("2006-01-02 15:04"))
	for _, file := range body.Files {
		fmt.Fprintf(w, `<div>[%s]</div>`, escape(file.Name))
	}
	fmt.Fprint(w, "</div>")
	if body.HTML == "" {
		fmt.Fprintf(w, `<div class="sheaf-text">%s</div>`, escape(body.Text))
		return
	}
	fmt.Fprint(w, metaTag.ReplaceAllString(body.HTML, "<x-meta"))
}

func bundleName() string { return "Sheaf " + time.Now().Format("2006-01-02") + ".sheaf" }

// metaTag can send the page to another site.
var metaTag = regexp.MustCompile(`(?i)<meta`)

func plainLang(text string) string {
	if len(text) > 12 || strings.ContainsFunc(text, func(char rune) bool { return char != '-' && (char < 'A' || char > 'z') }) {
		return ""
	}
	return text
}

// written takes a mail with files: one JSON part "mail", then the files.
func written[T any](mux *http.ServeMux, path string, work func(compose.Draft) (T, error)) {
	mux.HandleFunc("POST /api/"+path, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxDraft)
		draft := compose.Draft{}
		parts, err := r.MultipartReader()
		for err == nil {
			var part *multipart.Part
			var data []byte
			if part, err = parts.NextPart(); err != nil {
				break
			}
			if data, err = io.ReadAll(part); err != nil {
				break
			}
			if part.FormName() == "mail" {
				files := draft.Files
				err = json.Unmarshal(data, &draft)
				draft.Files = files
			} else {
				draft.Files = append(draft.Files, mailbox.File{Name: part.FileName(), Size: len(data), Data: data})
			}
		}
		if big := new(http.MaxBytesError); errors.As(err, &big) {
			reply(w, nil, errors.New("The files are too big. The limit is 20 MB"))
			return
		}
		if !errors.Is(err, io.EOF) {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		value, err := work(draft)
		reply(w, value, err)
	})
}

func post[T any](mux *http.ServeMux, path string, work func(T) (any, error)) {
	mux.HandleFunc("POST /api/"+path, func(w http.ResponseWriter, r *http.Request) {
		var request T
		if !decode(w, r, maxRequest, &request) {
			return
		}
		value, err := work(request)
		reply(w, value, err)
	})
}

func reply(w http.ResponseWriter, value any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusConflict)
		value = map[string]string{"error": err.Error()}
	}
	encode(w, value)
}

func encode(writer io.Writer, value any) { _ = json.NewEncoder(writer).Encode(value) } // the page can be closed

func decode(w http.ResponseWriter, r *http.Request, limit int64, value any) bool {
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(value)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
	}
	return err == nil
}
