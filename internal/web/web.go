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
	"io/fs"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/403-html/sheaf/internal/app"
	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/store"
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
func New(a *app.App, port int, token string, demo bool, desk *Desk) (*Server, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, err
	}
	host := ln.Addr().String()
	cookie := "sheaf_" + host[len("127.0.0.1:"):]

	sign := signer(rand.Text())
	mux := routes(a, demo, desk, sign)
	same := func(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		safeHeaders(w)
		// The host check stops other sites that point their name at 127.0.0.1.
		if r.Host != host {
			http.Error(w, "wrong host", http.StatusForbidden)
			return
		}
		if t := r.URL.Query().Get("t"); r.Method == "GET" && r.URL.Path == "/" && same(t, token) {
			http.SetCookie(w, &http.Cookie{Name: cookie, Value: token, Path: "/", MaxAge: 365 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteStrictMode})
			if r.URL.Query().Has("window") {
				http.SetCookie(w, &http.Cookie{Name: windowCookie, Value: "1", Path: "/", MaxAge: 365 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteStrictMode})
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
		if c, err := r.Cookie(cookie); err != nil || !same(c.Value, token) {
			http.Error(w, NoLink, http.StatusForbidden)
			return
		}
		if r.Method != "GET" && r.Header.Get("Origin") != "http://"+host {
			http.Error(w, "wrong origin", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
	return &Server{"http://" + host + "/?t=" + token, &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}, ln}, nil
}

// Licenses is the text for the software inside Sheaf. tools/licenses writes it.
//
//go:embed licenses.txt
var Licenses string

// routes makes the page and the API of one App.
func routes(a *app.App, demo bool, desk *Desk, sign signer) *http.ServeMux {
	mux := http.NewServeMux()
	files, _ := fs.Sub(static, "static")
	mux.Handle("GET /", http.FileServerFS(files))
	var ready sync.Once
	window := func(r *http.Request) any {
		if desk == nil || !inWindow(r) {
			return nil
		}
		if desk.Ready != nil {
			ready.Do(desk.Ready)
		}
		w := map[string]any{"canStart": desk.Start != nil, "start": desk.Start != nil && desk.Start()}
		if desk.Update != nil {
			w["update"] = desk.Update.State()
		}
		return w
	}
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		st, err := a.State()
		reply(w, struct {
			*app.State
			Demo   bool `json:"demo"`
			Window any  `json:"window,omitempty"` // only for the page in the window
		}{st, demo, window(r)}, err)
	})
	// The page waits here for new mail.
	mux.HandleFunc("GET /api/news", func(w http.ResponseWriter, r *http.Request) {
		since, err := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
		if err != nil {
			since = -1
		}
		n, err := a.News(r.Context(), since)
		reply(w, n, err)
	})
	view := func(r *http.Request) app.Filter {
		q := r.URL.Query()
		n := func(k string) int { v, _ := strconv.Atoi(q.Get(k)); return max(v, 0) }
		return app.Filter{Account: int64(n("account")), Group: n("group"), Key: q.Get("key"), Folder: q.Get("folder"), Query: q.Get("q"),
			Unread: q.Has("unread"), Starred: q.Has("starred"), Near: q.Has("near"), Offset: n("offset"), Limit: min(n("limit"), 10000), Sort: q.Get("sort"), Asc: q.Has("asc")}
	}
	mux.HandleFunc("GET /api/mails", func(w http.ResponseWriter, r *http.Request) { p, err := a.List(view(r)); reply(w, p, err) })
	mux.HandleFunc("GET /api/inside", func(w http.ResponseWriter, r *http.Request) {
		p, err := a.Inside(r.Context(), view(r))
		reply(w, p, err)
	})
	mail := func(w http.ResponseWriter, r *http.Request) (*app.Item, *mailbox.Body, bool) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		it, b, err := a.Read(id)
		if err != nil {
			reply(w, nil, err)
		}
		return it, b, err == nil
	}
	blocked := func(it *app.Item, b *mailbox.Body) bool {
		bad, _ := a.BadSites(it, b)
		return unsafe(it) || len(bad) > 0
	}
	mux.HandleFunc("GET /api/mail/{id}", func(w http.ResponseWriter, r *http.Request) {
		if it, b, ok := mail(w, r); ok {
			bad, odd := a.BadSites(it, b)
			reply(w, map[string]any{"text": b.Text, "html": b.HTML != "", "files": b.Files, "replyTo": b.ReplyTo, "to": b.To, "cc": b.Cc, "bcc": b.Bcc, "unsub": app.UnsubFor(it, b),
				"size": b.Size, "origin": b.Origin, "away": app.AnswersAway(it, b), "bad": bad, "odd": odd}, nil)
		}
	})
	mux.HandleFunc("GET /api/mail/{id}/source", func(w http.ResponseWriter, r *http.Request) {
		if _, b, ok := mail(w, r); ok {
			text, lost := b.Source()
			reply(w, map[string]any{"text": text, "lost": lost}, nil)
		}
	})
	post(mux, "preview", func(q struct{ Text string }) (any, error) { h, _ := mailbox.Rich(q.Text); return h, nil })
	mux.HandleFunc("GET /api/mail/{id}/thread", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		items, err := a.Thread(r.Context(), id)
		reply(w, items, err)
	})
	mux.HandleFunc("GET /api/mail/{id}/html", func(w http.ResponseWriter, r *http.Request) {
		if it, b, ok := mail(w, r); ok {
			text, bad := b.HTML, blocked(it, b)
			if desk != nil && inWindow(r) && !bad {
				text = sign.linksOut(text)
			}
			mailPage(w, text, bad, r.URL.Query().Has("images"))
		}
	})
	mux.HandleFunc("GET /api/mail/{id}/print", func(w http.ResponseWriter, r *http.Request) {
		if it, b, ok := mail(w, r); ok && blocked(it, b) {
			http.Error(w, "not available", http.StatusForbidden)
		} else if ok {
			printPage(w, it, b, r.URL.Query().Get("lang"), r.URL.Query().Has("images"))
		}
	})
	mux.HandleFunc("GET /api/mail/{id}/file/{n}", func(w http.ResponseWriter, r *http.Request) {
		it, b, ok := mail(w, r)
		if !ok {
			return
		}
		n, err := strconv.Atoi(r.PathValue("n"))
		if err != nil || n < 0 || n >= len(b.Files) || blocked(it, b) {
			http.Error(w, "not available", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": b.Files[n].Name}))
		w.Write(b.Files[n].Data)
	})
	mux.HandleFunc("GET /api/export", func(w http.ResponseWriter, r *http.Request) {
		data, err := a.Export()
		if err != nil {
			reply(w, nil, err)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": bundleName()}))
		w.Write(data)
	})
	post(mux, "import", func(q app.Import) (any, error) { return a.Import(q) })
	if desk != nil {
		post(mux, "window/export", func(struct{}) (any, error) {
			data, e1 := a.Export()
			dir, e2 := desk.Folder()
			if err := errors.Join(e1, e2); err != nil {
				return nil, err
			}
			return saveFile(dir, mailbox.File{Name: bundleName(), Data: data})
		})
		post(mux, "window/news", func(q struct{ N int }) (any, error) {
			if desk.News != nil {
				desk.News(max(q.N, 0))
			}
			return true, nil
		})
		post(mux, "window/update", func(q struct{ Do string }) (any, error) { return desk.renew(a, q.Do) })
		post(mux, "window/given", func(struct{}) (any, error) {
			if desk.Given == nil {
				return "", nil
			}
			return desk.Given(), nil
		})
		post(mux, "window/open", func(q struct{ URL string }) (any, error) {
			if !outside(q.URL) {
				return nil, errors.New("Cannot open this link")
			}
			desk.Open(q.URL)
			return true, nil
		})
		post(mux, "window/start", func(q struct{ On bool }) (any, error) {
			if desk.SetStart == nil {
				return nil, errors.New("Unknown setting")
			}
			return true, desk.SetStart(q.On)
		})
		mux.HandleFunc("POST /api/window/print/{id}", func(w http.ResponseWriter, r *http.Request) {
			if it, b, ok := mail(w, r); ok && blocked(it, b) {
				http.Error(w, "not available", http.StatusForbidden)
			} else if ok {
				desk.Open(sign.paper(r.Host, r.PathValue("id"), r.URL.Query().Get("lang"), r.URL.Query().Has("images")))
				reply(w, true, nil)
			}
		})
		mux.HandleFunc("POST /api/window/save/{id}/{n}", func(w http.ResponseWriter, r *http.Request) {
			it, b, ok := mail(w, r)
			if !ok {
				return
			}
			n, err := strconv.Atoi(r.PathValue("n"))
			if err != nil || n < 0 || n >= len(b.Files) || blocked(it, b) {
				http.Error(w, "not available", http.StatusForbidden)
				return
			}
			dir, err := desk.Folder()
			if err != nil {
				reply(w, nil, err)
				return
			}
			name, err := saveFile(dir, b.Files[n])
			reply(w, name, err)
		})
	}
	mux.HandleFunc("GET /api/folder", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		id, _ := strconv.ParseInt(q.Get("account"), 10, 64)
		off, _ := strconv.Atoi(q.Get("offset"))
		p, err := a.Folder(id, q.Get("name"), q.Get("q"), max(off, 0))
		reply(w, p, err)
	})
	post(mux, "place", func(q struct {
		Role, Query string
		Account     int64
		From        map[int64]int
	}) (any, error) {
		return a.Place(q.Role, q.Account, q.Query, q.From)
	})
	mux.HandleFunc("GET /api/unsubs", func(w http.ResponseWriter, r *http.Request) { l, err := a.Unsubscribable(); reply(w, l, err) })
	post(mux, "unsub", func(q struct {
		ID   int64
		Risk bool
	}) (any, error) {
		return true, a.Unsubscribe(q.ID, q.Risk)
	})
	written(mux, "send", a.Queue)
	post(mux, "send/stop", func(q struct{ ID int64 }) (any, error) { return a.StopSend(q.ID), nil })
	mux.HandleFunc("GET /api/send/wait", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		s, err := a.WaitSend(r.Context(), id)
		reply(w, s, err)
	})
	mux.HandleFunc("GET /api/contacts", func(w http.ResponseWriter, r *http.Request) { l, err := a.Contacts(); reply(w, l, err) })
	written(mux, "draft/save", a.SaveDraft)
	post(mux, "draft/drop", func(q struct{ ID int64 }) (any, error) { return true, a.DropDraft(q.ID) })
	post(mux, "account/sending", func(q store.Account) (any, error) { return true, a.SetSending(q) })
	// "All" means the whole Suspicious group.
	type away struct {
		IDs     []int64
		All     bool
		Account int64
	}
	post(mux, "spam", func(q away) (any, error) {
		if q.All {
			return a.MoveSuspicious(q.Account, store.ToSpam)
		}
		return a.SpamMails(q.IDs)
	})
	post(mux, "delete", func(q away) (any, error) {
		if q.All {
			return a.MoveSuspicious(q.Account, store.ToTrash)
		}
		return a.DeleteMails(q.IDs)
	})
	type draft struct {
		Sender, Subject, Pattern, Action, To string
		Account                              int64
	}
	post(mux, "group", func(q draft) (any, error) {
		if q.Pattern != "" {
			return true, a.SetPatternGroup(q.Sender, q.Pattern, q.To)
		}
		return true, a.SetGroup(q.Sender, q.To)
	})
	post(mux, "pattern/preview", func(q draft) (any, error) { return a.PreviewPattern(q.Sender, q.Subject, q.Pattern, q.Account) })
	post(mux, "pattern/make", func(q draft) (any, error) { return a.MakePattern(q.Sender, q.Pattern, q.Action, q.Account) })
	post(mux, "sweep/preview", func(q app.SweepDraft) (any, error) { return a.PreviewSweep(q) })
	post(mux, "sweep/make", func(q app.SweepDraft) (any, error) { return a.MakeSweep(q) })
	post(mux, "sweep/remove", func(q struct{ ID int64 }) (any, error) { return true, a.DeleteSweep(q.ID) })
	post(mux, "archive", func(q struct{ IDs []int64 }) (any, error) { return a.ArchiveMails(q.IDs) })
	post(mux, "toinbox", func(q struct{ IDs []int64 }) (any, error) { return a.ToInbox(q.IDs) })
	post(mux, "batch", func(q struct{ Steps []app.Step }) (any, error) { return a.Batch(q.Steps) })
	post(mux, "flag", func(q struct {
		IDs      []int64
		Seen, On bool
	}) (any, error) {
		return true, a.SetFlag(q.IDs, q.Seen, q.On)
	})
	post(mux, "rule/make", func(q app.Timed) (any, error) { return a.MakeTimed(q) })
	post(mux, "read/all", func(q app.Filter) (any, error) { return a.ReadAll(q) })
	post(mux, "unsub/back", func(q struct{ Kind, Sender string }) (any, error) { return true, a.Rejoin(q.Kind, q.Sender) })
	post(mux, "rule/edit/preview", func(q app.RuleEdit) (any, error) { return a.PreviewEdit(q) })
	post(mux, "rule/edit", func(q app.RuleEdit) (any, error) { return a.EditRule(q) })
	post(mux, "rule/swap", func(q app.Swap) (any, error) { return a.SwapRule(q) })
	post(mux, "rule/all", func(q struct{ ID int64 }) (any, error) { return true, a.WidenRule(q.ID) })
	mux.HandleFunc("GET /api/queued", func(w http.ResponseWriter, r *http.Request) { reply(w, a.Queued(), nil) })
	mux.HandleFunc("GET /api/progress", func(w http.ResponseWriter, r *http.Request) { reply(w, a.Progress(), nil) })
	mux.HandleFunc("POST /api/scan", func(w http.ResponseWriter, r *http.Request) { res, err := a.Scan(); reply(w, res, err) })
	post(mux, "decide", func(q app.Request) (any, error) { return a.Decide(q) })
	post(mux, "log/count", func(q app.OldLog) (any, error) { return a.CountLog(q) })
	post(mux, "log/clean", func(q app.OldLog) (any, error) { return a.CleanLog(q) })
	post(mux, "undo", func(q struct{ ID int64 }) (any, error) {
		n, miss, err := a.Undo(q.ID)
		return map[string]int{"restored": n, "missing": miss}, err
	})
	post(mux, "account/add", func(q struct {
		store.Account
		Password string `json:"password"`
	}) (any, error) {
		note, err := a.AddAccount(q.Account, q.Password)
		return map[string]string{"note": note}, err
	})
	mux.HandleFunc("GET /api/account/{id}/folders", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		f, err := a.Folders(id)
		reply(w, f, err)
	})
	mux.HandleFunc("GET /api/discover", func(w http.ResponseWriter, r *http.Request) {
		s, err := app.Discover(r.Context(), r.URL.Query().Get("address"))
		reply(w, s, err)
	})
	post(mux, "account/name", func(q struct {
		ID   int64
		Name string
	}) (any, error) {
		return true, a.RenameAccount(q.ID, q.Name)
	})
	post(mux, "account/folders", func(q app.Folders) (any, error) { return true, a.SetFolders(q) })
	post(mux, "account/remove", func(q struct{ ID int64 }) (any, error) { return true, a.RemoveAccount(q.ID) })
	post(mux, "rule/remove", func(q struct{ IDs []int64 }) (any, error) {
		for _, id := range q.IDs {
			if err := a.DeleteRule(id); err != nil {
				return nil, err
			}
		}
		return true, nil
	})
	post(mux, "builtin", func(q struct {
		Name string
		classify.Builtin
	}) (any, error) {
		return true, a.SetBuiltin(q.Name, q.Builtin)
	})
	post(mux, "pref", func(q struct{ Name, Value string }) (any, error) { return true, a.SetPref(q.Name, q.Value) })
	post(mux, "sites", func(q struct{ On bool }) (any, error) { return a.SetSites(q.On) })
	post(mux, "visit", func(q struct {
		Places []string
		Newest int64
	}) (any, error) {
		return true, a.Visit(q.Places, q.Newest)
	})
	post(mux, "group/save", func(q app.GroupEdit) (any, error) { return a.SaveGroup(q) })
	mux.HandleFunc("GET /api/shelve", func(w http.ResponseWriter, r *http.Request) { s, err := a.Shelves(); reply(w, s, err) })
	post(mux, "shelve", func(q struct {
		Groups []app.Shelving
		Tidy   bool
	}) (any, error) {
		return a.Shelve(q.Groups, q.Tidy)
	})
	post(mux, "group/remove", func(q struct{ Name string }) (any, error) { return true, a.RemoveGroup(q.Name) })
	post(mux, "builtin/reset", func(q struct{ Name string }) (any, error) { return true, a.ResetBuiltin(q.Name) })
	post(mux, "mark/remove", func(q store.Mark) (any, error) { return true, a.DeleteMark(q) })
	return mux
}

func safeHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; font-src 'self'; frame-src 'self'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
}

// unsafe mail gets no links, no remote images and no file downloads.
func unsafe(it *app.Item) bool {
	return it.Group == app.Suspicious || it.Group == app.Spam || it.Warn != ""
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
func printPage(w http.ResponseWriter, it *app.Item, b *mailbox.Body, lang string, images bool) {
	img, key, e := "data:", rand.Text(), html.EscapeString
	if images {
		img += " https:"
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src "+img+"; script-src 'nonce-"+key+"'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'; sandbox allow-scripts allow-modals")
	w.Header().Set("X-DNS-Prefetch-Control", "off")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	from := it.Addr
	if it.Name != "" && !it.Mine && it.Name != it.Addr {
		from = it.Name + " <" + it.Addr + ">"
	}
	fmt.Fprintf(w, `<!doctype html><title>%s</title><style>:root{color-scheme:light;background:#fff}body{margin:20px;font:14px/1.5 system-ui,sans-serif;color:#1b1d22;overflow-wrap:anywhere}img{max-width:100%%;height:auto}.sheaf-head{border-bottom:1px solid #bbb;margin-bottom:16px;padding-bottom:12px}.sheaf-head h1{font-size:20px;margin:0 0 8px}.sheaf-text{white-space:pre-wrap}</style>`+
		`<script nonce="%s">addEventListener("load",()=>{const t=document.querySelector("time");try{t.textContent=new Date(%d).toLocaleString(%q||undefined,{dateStyle:"full",timeStyle:"short"})}catch{}print()})</script>`+
		`<div class="sheaf-head"><h1>%s</h1><div>%s</div>`, e(it.Subject), key, it.Date*1000, plainLang(lang), e(it.Subject), e(from))
	for _, l := range []struct {
		sign string
		list []string
	}{{"\u2192", b.To}, {"Cc:", b.Cc}} {
		if len(l.list) > 0 {
			fmt.Fprintf(w, `<div>%s %s</div>`, l.sign, e(strings.Join(l.list, ", ")))
		}
	}
	fmt.Fprintf(w, `<div><time>%s</time></div>`, time.Unix(it.Date, 0).Format("2006-01-02 15:04"))
	for _, f := range b.Files {
		fmt.Fprintf(w, `<div>[%s]</div>`, e(f.Name))
	}
	fmt.Fprint(w, "</div>")
	if b.HTML == "" {
		fmt.Fprintf(w, `<div class="sheaf-text">%s</div>`, e(b.Text))
		return
	}
	fmt.Fprint(w, metaTag.ReplaceAllString(b.HTML, "<x-meta"))
}

func bundleName() string { return "Sheaf " + time.Now().Format("2006-01-02") + ".sheaf" }

// metaTag can send the page to another site.
var metaTag = regexp.MustCompile(`(?i)<meta`)

func plainLang(s string) string {
	if len(s) > 12 || strings.ContainsFunc(s, func(r rune) bool { return r != '-' && (r < 'A' || r > 'z') }) {
		return ""
	}
	return s
}

// written takes a mail with files: one JSON part "mail", then the files.
func written[T any](mux *http.ServeMux, path string, f func(app.Draft) (T, error)) {
	mux.HandleFunc("POST /api/"+path, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
		d := app.Draft{}
		parts, err := r.MultipartReader()
		for err == nil {
			var p *multipart.Part
			var b []byte
			if p, err = parts.NextPart(); err != nil {
				break
			}
			if b, err = io.ReadAll(p); err != nil {
				break
			}
			if p.FormName() == "mail" {
				files := d.Files
				err = json.Unmarshal(b, &d)
				d.Files = files
			} else {
				d.Files = append(d.Files, mailbox.File{Name: p.FileName(), Size: len(b), Data: b})
			}
		}
		if big := new(http.MaxBytesError); errors.As(err, &big) {
			reply(w, nil, errors.New("The files are too big. The limit is 20 MB"))
			return
		}
		if err != io.EOF {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		v, err := f(d)
		reply(w, v, err)
	})
}

func post[T any](mux *http.ServeMux, path string, f func(T) (any, error)) {
	mux.HandleFunc("POST /api/"+path, func(w http.ResponseWriter, r *http.Request) {
		var q T
		if !decode(w, r, 4<<20, &q) {
			return
		}
		v, err := f(q)
		reply(w, v, err)
	})
}

func reply(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusConflict)
		v = map[string]string{"error": err.Error()}
	}
	encode(w, v)
}

func encode(w io.Writer, v any) { json.NewEncoder(w).Encode(v) }

func decode(w http.ResponseWriter, r *http.Request, limit int64, v any) bool {
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(v)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
	}
	return err == nil
}
