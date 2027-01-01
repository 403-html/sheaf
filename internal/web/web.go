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

// routes makes the page and the API of one App.
func routes(engine *app.App, demo bool, desk *Desk, sign signer) *http.ServeMux {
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
		info := map[string]any{"canStart": desk.Start != nil, "start": desk.Start != nil && desk.Start()}
		if desk.Update != nil {
			info["update"] = desk.Update.State()
		}
		return info
	}
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		state, err := engine.State()
		reply(w, struct {
			*app.State
			Demo   bool `json:"demo"`
			Window any  `json:"window,omitempty"` // only for the page in the window
		}{state, demo, window(r)}, err)
	})
	// The page waits here for new mail.
	mux.HandleFunc("GET /api/news", func(w http.ResponseWriter, r *http.Request) {
		since, err := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
		if err != nil {
			since = -1
		}
		count, err := engine.News(r.Context(), since)
		reply(w, count, err)
	})
	view := func(r *http.Request) app.Filter {
		values := r.URL.Query()
		number := func(key string) int { value, _ := strconv.Atoi(values.Get(key)); return max(value, 0) }
		return app.Filter{Account: int64(number("account")), Group: number("group"), Key: values.Get("key"), Folder: values.Get("folder"), Query: values.Get("q"),
			Unread: values.Has("unread"), Starred: values.Has("starred"), Near: values.Has("near"), Offset: number("offset"), Limit: min(number("limit"), maxPage), Sort: values.Get("sort"), Asc: values.Has("asc")}
	}
	mux.HandleFunc("GET /api/mails", func(w http.ResponseWriter, r *http.Request) { found, err := engine.List(view(r)); reply(w, found, err) })
	mux.HandleFunc("GET /api/inside", func(w http.ResponseWriter, r *http.Request) {
		found, err := engine.Inside(r.Context(), view(r))
		reply(w, found, err)
	})
	mail := func(w http.ResponseWriter, r *http.Request) (*app.Item, *mailbox.Body, bool) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		item, body, err := engine.Read(id)
		if err != nil {
			reply(w, nil, err)
		}
		return item, body, err == nil
	}
	blocked := func(item *app.Item, body *mailbox.Body) bool {
		bad, _ := engine.BadSites(item, body)
		return unsafe(item) || len(bad) > 0
	}
	mux.HandleFunc("GET /api/mail/{id}", func(w http.ResponseWriter, r *http.Request) {
		if item, body, ok := mail(w, r); ok {
			bad, odd := engine.BadSites(item, body)
			reply(w, map[string]any{"text": body.Text, "html": body.HTML != "", "files": body.Files, "replyTo": body.ReplyTo, "to": body.To, "cc": body.Cc, "bcc": body.Bcc, "unsub": app.UnsubFor(item, body),
				"size": body.Size, "origin": body.Origin, "away": app.AnswersAway(item, body), "bad": bad, "odd": odd}, nil)
		}
	})
	mux.HandleFunc("GET /api/mail/{id}/source", func(w http.ResponseWriter, r *http.Request) {
		if _, body, ok := mail(w, r); ok {
			text, lost := body.Source()
			reply(w, map[string]any{"text": text, "lost": lost}, nil)
		}
	})
	post(mux, "preview", func(request struct{ Text string }) (any, error) {
		host, _ := mailbox.Rich(request.Text)
		return host, nil
	})
	mux.HandleFunc("GET /api/mail/{id}/thread", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		items, err := engine.Thread(r.Context(), id)
		reply(w, items, err)
	})
	mux.HandleFunc("GET /api/mail/{id}/html", func(w http.ResponseWriter, r *http.Request) {
		if item, body, ok := mail(w, r); ok {
			text, bad := body.HTML, blocked(item, body)
			if desk != nil && inWindow(r) && !bad {
				text = sign.linksOut(text)
			}
			mailPage(w, text, bad, r.URL.Query().Has("images"))
		}
	})
	mux.HandleFunc("GET /api/mail/{id}/print", func(w http.ResponseWriter, r *http.Request) {
		if item, body, ok := mail(w, r); ok && blocked(item, body) {
			http.Error(w, "not available", http.StatusForbidden)
		} else if ok {
			printPage(w, item, body, r.URL.Query().Get("lang"), r.URL.Query().Has("images"))
		}
	})
	mux.HandleFunc("GET /api/mail/{id}/file/{n}", func(w http.ResponseWriter, r *http.Request) {
		item, body, ok := mail(w, r)
		if !ok {
			return
		}
		count, err := strconv.Atoi(r.PathValue("n"))
		if err != nil || count < 0 || count >= len(body.Files) || blocked(item, body) {
			http.Error(w, "not available", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": body.Files[count].Name}))
		w.Write(body.Files[count].Data)
	})
	mux.HandleFunc("GET /api/export", func(w http.ResponseWriter, _ *http.Request) {
		data, err := engine.Export()
		if err != nil {
			reply(w, nil, err)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": bundleName()}))
		w.Write(data)
	})
	post(mux, "import", func(request app.Import) (any, error) { return engine.Import(request) })
	if desk != nil {
		post(mux, "window/export", func(struct{}) (any, error) {
			data, dataErr := engine.Export()
			dir, dirErr := desk.Folder()
			if err := errors.Join(dataErr, dirErr); err != nil {
				return nil, err
			}
			return saveFile(dir, mailbox.File{Name: bundleName(), Data: data})
		})
		post(mux, "window/news", func(request struct{ N int }) (any, error) {
			if desk.News != nil {
				desk.News(max(request.N, 0))
			}
			return true, nil
		})
		post(mux, "window/update", func(request struct{ Do string }) (any, error) { return desk.renew(engine, request.Do) })
		post(mux, "window/given", func(struct{}) (any, error) {
			if desk.Given == nil {
				return "", nil
			}
			return desk.Given(), nil
		})
		post(mux, "window/open", func(request struct{ URL string }) (any, error) {
			if !outside(request.URL) {
				return nil, errors.New("Cannot open this link")
			}
			desk.Open(request.URL)
			return true, nil
		})
		post(mux, "window/start", func(request struct{ On bool }) (any, error) {
			if desk.SetStart == nil {
				return nil, errors.New("Unknown setting")
			}
			return true, desk.SetStart(request.On)
		})
		mux.HandleFunc("POST /api/window/print/{id}", func(w http.ResponseWriter, r *http.Request) {
			if item, body, ok := mail(w, r); ok && blocked(item, body) {
				http.Error(w, "not available", http.StatusForbidden)
			} else if ok {
				desk.Open(sign.paper(r.Host, r.PathValue("id"), r.URL.Query().Get("lang"), r.URL.Query().Has("images")))
				reply(w, true, nil)
			}
		})
		mux.HandleFunc("POST /api/window/save/{id}/{n}", func(w http.ResponseWriter, r *http.Request) {
			item, body, ok := mail(w, r)
			if !ok {
				return
			}
			count, err := strconv.Atoi(r.PathValue("n"))
			if err != nil || count < 0 || count >= len(body.Files) || blocked(item, body) {
				http.Error(w, "not available", http.StatusForbidden)
				return
			}
			dir, err := desk.Folder()
			if err != nil {
				reply(w, nil, err)
				return
			}
			name, err := saveFile(dir, body.Files[count])
			reply(w, name, err)
		})
	}
	mux.HandleFunc("GET /api/folder", func(w http.ResponseWriter, r *http.Request) {
		values := r.URL.Query()
		id, _ := strconv.ParseInt(values.Get("account"), 10, 64)
		off, _ := strconv.Atoi(values.Get("offset"))
		found, err := engine.Folder(id, values.Get("name"), values.Get("q"), max(off, 0))
		reply(w, found, err)
	})
	post(mux, "place", func(request struct {
		Role, Query string
		Account     int64
		From        map[int64]int
	}) (any, error) {
		return engine.Place(request.Role, request.Account, request.Query, request.From)
	})
	mux.HandleFunc("GET /api/unsubs", func(w http.ResponseWriter, _ *http.Request) {
		leaves, err := engine.Unsubscribable()
		reply(w, leaves, err)
	})
	post(mux, "unsub", func(request struct {
		ID   int64
		Risk bool
	}) (any, error) {
		return true, engine.Unsubscribe(request.ID, request.Risk)
	})
	written(mux, "send", engine.Queue)
	post(mux, "send/stop", func(request struct{ ID int64 }) (any, error) { return engine.StopSend(request.ID), nil })
	mux.HandleFunc("GET /api/send/wait", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		sent, err := engine.WaitSend(r.Context(), id)
		reply(w, sent, err)
	})
	mux.HandleFunc("GET /api/contacts", func(w http.ResponseWriter, _ *http.Request) {
		contacts, err := engine.Contacts()
		reply(w, contacts, err)
	})
	written(mux, "draft/save", engine.SaveDraft)
	post(mux, "draft/drop", func(request struct{ ID int64 }) (any, error) { return true, engine.DropDraft(request.ID) })
	post(mux, "account/sending", func(account store.Account) (any, error) { return true, engine.SetSending(account) })
	// "All" means the whole Suspicious group.
	type away struct {
		IDs     []int64
		All     bool
		Account int64
	}
	post(mux, "spam", func(request away) (any, error) {
		if request.All {
			return engine.MoveSuspicious(request.Account, store.ToSpam)
		}
		return engine.SpamMails(request.IDs)
	})
	post(mux, "delete", func(request away) (any, error) {
		if request.All {
			return engine.MoveSuspicious(request.Account, store.ToTrash)
		}
		return engine.DeleteMails(request.IDs)
	})
	type draft struct {
		Sender, Subject, Pattern, Action, To string
		Account                              int64
	}
	post(mux, "group", func(request draft) (any, error) {
		if request.Pattern != "" {
			return true, engine.SetPatternGroup(request.Sender, request.Pattern, request.To)
		}
		return true, engine.SetGroup(request.Sender, request.To)
	})
	post(mux, "pattern/preview", func(request draft) (any, error) {
		return engine.PreviewPattern(request.Sender, request.Subject, request.Pattern, request.Account)
	})
	post(mux, "pattern/make", func(request draft) (any, error) {
		return engine.MakePattern(request.Sender, request.Pattern, request.Action, request.Account)
	})
	post(mux, "sweep/preview", func(draft app.SweepDraft) (any, error) { return engine.PreviewSweep(draft) })
	post(mux, "sweep/make", func(draft app.SweepDraft) (any, error) { return engine.MakeSweep(draft) })
	post(mux, "sweep/remove", func(request struct{ ID int64 }) (any, error) { return true, engine.DeleteSweep(request.ID) })
	post(mux, "archive", func(request struct{ IDs []int64 }) (any, error) { return engine.ArchiveMails(request.IDs) })
	post(mux, "toinbox", func(request struct{ IDs []int64 }) (any, error) { return engine.ToInbox(request.IDs) })
	post(mux, "batch", func(request struct{ Steps []app.Step }) (any, error) { return engine.Batch(request.Steps) })
	post(mux, "flag", func(request struct {
		IDs      []int64
		Seen, On bool
	}) (any, error) {
		return true, engine.SetFlag(request.IDs, request.Seen, request.On)
	})
	post(mux, "rule/make", func(timed app.Timed) (any, error) { return engine.MakeTimed(timed) })
	post(mux, "read/all", func(filter app.Filter) (any, error) { return engine.ReadAll(filter) })
	post(mux, "unsub/back", func(request struct{ Kind, Sender string }) (any, error) {
		return true, engine.Rejoin(request.Kind, request.Sender)
	})
	post(mux, "rule/edit/preview", func(edit app.RuleEdit) (any, error) { return engine.PreviewEdit(edit) })
	post(mux, "rule/edit", func(edit app.RuleEdit) (any, error) { return engine.EditRule(edit) })
	post(mux, "rule/swap", func(swap app.Swap) (any, error) { return engine.SwapRule(swap) })
	post(mux, "rule/all", func(request struct{ ID int64 }) (any, error) { return true, engine.WidenRule(request.ID) })
	mux.HandleFunc("GET /api/queued", func(w http.ResponseWriter, _ *http.Request) { reply(w, engine.Queued(), nil) })
	mux.HandleFunc("GET /api/progress", func(w http.ResponseWriter, _ *http.Request) { reply(w, engine.Progress(), nil) })
	mux.HandleFunc("POST /api/scan", func(w http.ResponseWriter, _ *http.Request) { res, err := engine.Scan(); reply(w, res, err) })
	post(mux, "decide", func(request app.Request) (any, error) { return engine.Decide(request) })
	post(mux, "log/count", func(request app.OldLog) (any, error) { return engine.CountLog(request) })
	post(mux, "log/clean", func(request app.OldLog) (any, error) { return engine.CleanLog(request) })
	post(mux, "undo", func(request struct{ ID int64 }) (any, error) {
		count, miss, err := engine.Undo(request.ID)
		return map[string]int{"restored": count, "missing": miss}, err
	})
	post(mux, "account/add", func(request struct {
		store.Account
		Password string `json:"password"`
	}) (any, error) {
		note, err := engine.AddAccount(request.Account, request.Password)
		return map[string]string{"note": note}, err
	})
	mux.HandleFunc("GET /api/account/{id}/folders", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		folders, err := engine.Folders(id)
		reply(w, folders, err)
	})
	mux.HandleFunc("GET /api/discover", func(w http.ResponseWriter, r *http.Request) {
		setup, err := app.Discover(r.Context(), r.URL.Query().Get("address"))
		reply(w, setup, err)
	})
	post(mux, "account/name", func(request struct {
		ID   int64
		Name string
	}) (any, error) {
		return true, engine.RenameAccount(request.ID, request.Name)
	})
	post(mux, "account/folders", func(folders app.Folders) (any, error) { return true, engine.SetFolders(folders) })
	post(mux, "account/remove", func(request struct{ ID int64 }) (any, error) { return true, engine.RemoveAccount(request.ID) })
	post(mux, "rule/remove", func(request struct{ IDs []int64 }) (any, error) {
		for _, id := range request.IDs {
			if err := engine.DeleteRule(id); err != nil {
				return nil, err
			}
		}
		return true, nil
	})
	post(mux, "builtin", func(request struct {
		Name string
		classify.Builtin
	}) (any, error) {
		return true, engine.SetBuiltin(request.Name, request.Builtin)
	})
	post(mux, "pref", func(request struct{ Name, Value string }) (any, error) {
		return true, engine.SetPref(request.Name, request.Value)
	})
	post(mux, "sites", func(request struct{ On bool }) (any, error) { return engine.SetSites(request.On) })
	post(mux, "visit", func(request struct {
		Places []string
		Newest int64
	}) (any, error) {
		return true, engine.Visit(request.Places, request.Newest)
	})
	post(mux, "group/save", func(edit app.GroupEdit) (any, error) { return engine.SaveGroup(edit) })
	mux.HandleFunc("GET /api/shelve", func(w http.ResponseWriter, _ *http.Request) { shelves, err := engine.Shelves(); reply(w, shelves, err) })
	post(mux, "shelve", func(request struct {
		Groups []app.Shelving
		Tidy   bool
	}) (any, error) {
		return engine.Shelve(request.Groups, request.Tidy)
	})
	post(mux, "group/remove", func(request struct{ Name string }) (any, error) { return true, engine.RemoveGroup(request.Name) })
	post(mux, "builtin/reset", func(request struct{ Name string }) (any, error) { return true, engine.ResetBuiltin(request.Name) })
	post(mux, "mark/remove", func(mark store.Mark) (any, error) { return true, engine.DeleteMark(mark) })
	return mux
}

func safeHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; font-src 'self'; frame-src 'self'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
}

// unsafe mail gets no links, no remote images and no file downloads.
func unsafe(item *app.Item) bool {
	return item.Group == app.Suspicious || item.Group == app.Spam || item.Warn != ""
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
func printPage(w http.ResponseWriter, item *app.Item, body *mailbox.Body, lang string, images bool) {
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
func written[T any](mux *http.ServeMux, path string, work func(app.Draft) (T, error)) {
	mux.HandleFunc("POST /api/"+path, func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxDraft)
		draft := app.Draft{}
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
