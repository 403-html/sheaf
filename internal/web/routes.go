package web

import (
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"strconv"
	"sync"

	"github.com/403-html/sheaf/internal/app"
	"github.com/403-html/sheaf/internal/classify"
	"github.com/403-html/sheaf/internal/compose"
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/discover"
	"github.com/403-html/sheaf/internal/mailbox"
	"github.com/403-html/sheaf/internal/moves"
	"github.com/403-html/sheaf/internal/rules"
	"github.com/403-html/sheaf/internal/search"
	"github.com/403-html/sheaf/internal/shelves"
	"github.com/403-html/sheaf/internal/store"
)

// pageAPI answers the requests of the page for one App.
type pageAPI struct {
	engine *app.App
	desk   *Desk // nil without a window
	sign   signer
	demo   bool
	ready  sync.Once // the window tells one time that its page is there
}

// routes makes the page and the API of one App.
func routes(engine *app.App, demo bool, desk *Desk, sign signer) *http.ServeMux {
	mux := http.NewServeMux()
	files, _ := fs.Sub(static, "static")
	mux.Handle("GET /", http.FileServerFS(files))
	api := &pageAPI{engine: engine, desk: desk, sign: sign, demo: demo}
	for _, add := range []func(*http.ServeMux){api.lists, api.mails, api.writing, api.moves, api.rules, api.groups, api.accounts, api.settings} {
		add(mux)
	}
	if desk != nil {
		api.window(mux)
		api.windowFiles(mux)
	}
	return mux
}

// state is the part of the answer that only the page in the window gets.
func (p *pageAPI) state(r *http.Request) any {
	if p.desk == nil || !inWindow(r) {
		return nil
	}
	if p.desk.Ready != nil {
		p.ready.Do(p.desk.Ready)
	}
	info := map[string]any{"canStart": p.desk.Start != nil, "start": p.desk.Start != nil && p.desk.Start()}
	if p.desk.Update != nil {
		info["update"] = p.desk.Update.State()
	}
	return info
}

func filterOf(r *http.Request) search.Filter {
	values := r.URL.Query()
	number := func(key string) int { value, _ := strconv.Atoi(values.Get(key)); return max(value, 0) }
	return search.Filter{Account: int64(number("account")), Group: number("group"), Key: values.Get("key"), Folder: values.Get("folder"), Query: values.Get("q"),
		Unread: values.Has("unread"), Starred: values.Has("starred"), Near: values.Has("near"), Offset: number("offset"), Limit: min(number("limit"), maxPage), Sort: values.Get("sort"), Asc: values.Has("asc")}
}

func (p *pageAPI) mail(w http.ResponseWriter, r *http.Request) (*core.Item, *mailbox.Body, bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	item, body, err := p.engine.Read(id)
	if err != nil {
		reply(w, nil, err)
	}
	return item, body, err == nil
}

// blocked is true for a mail that gets no links and no files.
func (p *pageAPI) blocked(item *core.Item, body *mailbox.Body) bool {
	bad, _ := p.engine.BadSites(item, body)
	return unsafe(item) || len(bad) > 0
}

// lists has the state of the app and its lists of mail.
func (p *pageAPI) lists(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		state, err := p.engine.State()
		reply(w, struct {
			*app.State
			Demo   bool `json:"demo"`
			Window any  `json:"window,omitempty"` // only for the page in the window
		}{state, p.demo, p.state(r)}, err)
	})
	// The page waits here for new mail.
	mux.HandleFunc("GET /api/news", func(w http.ResponseWriter, r *http.Request) {
		since, err := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
		if err != nil {
			since = -1
		}
		count, err := p.engine.News(r.Context(), since)
		reply(w, count, err)
	})
	mux.HandleFunc("GET /api/mails", func(w http.ResponseWriter, r *http.Request) {
		found, err := p.engine.List(filterOf(r))
		reply(w, found, err)
	})
	mux.HandleFunc("GET /api/inside", func(w http.ResponseWriter, r *http.Request) {
		found, err := p.engine.Inside(r.Context(), filterOf(r))
		reply(w, found, err)
	})
	mux.HandleFunc("GET /api/folder", func(w http.ResponseWriter, r *http.Request) {
		values := r.URL.Query()
		id, _ := strconv.ParseInt(values.Get("account"), 10, 64)
		off, _ := strconv.Atoi(values.Get("offset"))
		found, err := p.engine.Folder(id, values.Get("name"), values.Get("q"), max(off, 0))
		reply(w, found, err)
	})
	post(mux, "place", func(request struct {
		Role, Query string
		Account     int64
		From        map[int64]int
	}) (any, error) {
		return p.engine.Place(request.Role, request.Account, request.Query, request.From)
	})
	mux.HandleFunc("GET /api/queued", func(w http.ResponseWriter, _ *http.Request) { reply(w, p.engine.Queued(), nil) })
	mux.HandleFunc("GET /api/progress", func(w http.ResponseWriter, _ *http.Request) { reply(w, p.engine.Progress(), nil) })
	mux.HandleFunc("POST /api/scan", func(w http.ResponseWriter, _ *http.Request) { res, err := p.engine.Scan(); reply(w, res, err) })
	post(mux, "visit", func(request struct {
		Places []string
		Newest int64
	}) (any, error) {
		return true, p.engine.Visit(request.Places, request.Newest)
	})
}

// mails opens one mail.
func (p *pageAPI) mails(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/mail/{id}", func(w http.ResponseWriter, r *http.Request) {
		if item, body, ok := p.mail(w, r); ok {
			bad, odd := p.engine.BadSites(item, body)
			reply(w, map[string]any{"text": body.Text, "html": body.HTML != "", "files": body.Files, "replyTo": body.ReplyTo, "to": body.To, "cc": body.Cc, "bcc": body.Bcc, "unsub": compose.UnsubFor(item, body),
				"size": body.Size, "origin": body.Origin, "away": core.AnswersAway(item, body), "bad": bad, "odd": odd}, nil)
		}
	})
	mux.HandleFunc("GET /api/mail/{id}/source", func(w http.ResponseWriter, r *http.Request) {
		if _, body, ok := p.mail(w, r); ok {
			text, lost := body.Source()
			reply(w, map[string]any{"text": text, "lost": lost}, nil)
		}
	})
	mux.HandleFunc("GET /api/mail/{id}/thread", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		items, err := p.engine.Thread(r.Context(), id)
		reply(w, items, err)
	})
	mux.HandleFunc("GET /api/mail/{id}/html", func(w http.ResponseWriter, r *http.Request) {
		if item, body, ok := p.mail(w, r); ok {
			text, bad := body.HTML, p.blocked(item, body)
			if p.desk != nil && inWindow(r) && !bad {
				text = p.sign.linksOut(text)
			}
			mailPage(w, text, bad, r.URL.Query().Has("images"))
		}
	})
	mux.HandleFunc("GET /api/mail/{id}/print", func(w http.ResponseWriter, r *http.Request) {
		if item, body, ok := p.mail(w, r); ok && p.blocked(item, body) {
			http.Error(w, "not available", http.StatusForbidden)
		} else if ok {
			printPage(w, item, body, r.URL.Query().Get("lang"), r.URL.Query().Has("images"))
		}
	})
	mux.HandleFunc("GET /api/mail/{id}/file/{n}", func(w http.ResponseWriter, r *http.Request) {
		item, body, ok := p.mail(w, r)
		if !ok {
			return
		}
		count, err := strconv.Atoi(r.PathValue("n"))
		if err != nil || count < 0 || count >= len(body.Files) || p.blocked(item, body) {
			http.Error(w, "not available", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": body.Files[count].Name}))
		w.Write(body.Files[count].Data)
	})
}

// writing sends mail and keeps drafts.
func (p *pageAPI) writing(mux *http.ServeMux) {
	post(mux, "preview", func(request struct{ Text string }) (any, error) {
		host, _ := mailbox.Rich(request.Text)
		return host, nil
	})
	written(mux, "send", p.engine.Queue)
	post(mux, "send/stop", func(request struct{ ID int64 }) (any, error) { return p.engine.StopSend(request.ID), nil })
	mux.HandleFunc("GET /api/send/wait", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		sent, err := p.engine.WaitSend(r.Context(), id)
		reply(w, sent, err)
	})
	mux.HandleFunc("GET /api/contacts", func(w http.ResponseWriter, _ *http.Request) {
		contacts, err := p.engine.Contacts()
		reply(w, contacts, err)
	})
	written(mux, "draft/save", p.engine.SaveDraft)
	post(mux, "draft/drop", func(request struct{ ID int64 }) (any, error) { return true, p.engine.DropDraft(request.ID) })
}

// moves has what a click does with mails, and the way back.
func (p *pageAPI) moves(mux *http.ServeMux) {
	// "All" means the whole Suspicious group.
	type away struct {
		IDs     []int64
		All     bool
		Account int64
	}
	post(mux, "spam", func(request away) (any, error) {
		if request.All {
			return p.engine.MoveSuspicious(request.Account, store.ToSpam)
		}
		return p.engine.SpamMails(request.IDs)
	})
	post(mux, "delete", func(request away) (any, error) {
		if request.All {
			return p.engine.MoveSuspicious(request.Account, store.ToTrash)
		}
		return p.engine.DeleteMails(request.IDs)
	})
	post(mux, "archive", func(request struct{ IDs []int64 }) (any, error) { return p.engine.ArchiveMails(request.IDs) })
	post(mux, "toinbox", func(request struct{ IDs []int64 }) (any, error) { return p.engine.ToInbox(request.IDs) })
	post(mux, "batch", func(request struct{ Steps []app.Step }) (any, error) { return p.engine.Batch(request.Steps) })
	post(mux, "flag", func(request struct {
		IDs      []int64
		Seen, On bool
	}) (any, error) {
		return true, p.engine.SetFlag(request.IDs, request.Seen, request.On)
	})
	post(mux, "read/all", func(filter search.Filter) (any, error) { return p.engine.ReadAll(filter) })
	post(mux, "decide", func(request moves.Request) (any, error) { return p.engine.Decide(request) })
	post(mux, "log/count", func(request moves.OldLog) (any, error) { return p.engine.CountLog(request) })
	post(mux, "log/clean", func(request moves.OldLog) (any, error) { return p.engine.CleanLog(request) })
	post(mux, "undo", func(request struct{ ID int64 }) (any, error) {
		count, miss, err := p.engine.Undo(request.ID)
		return map[string]int{"restored": count, "missing": miss}, err
	})
	mux.HandleFunc("GET /api/unsubs", func(w http.ResponseWriter, _ *http.Request) {
		leaves, err := p.engine.Unsubscribable()
		reply(w, leaves, err)
	})
	post(mux, "unsub", func(request struct {
		ID   int64
		Risk bool
	}) (any, error) {
		return true, p.engine.Unsubscribe(request.ID, request.Risk)
	})
	post(mux, "unsub/back", func(request struct{ Kind, Sender string }) (any, error) {
		return true, p.engine.Rejoin(request.Kind, request.Sender)
	})
}

// rules makes and changes rules.
func (p *pageAPI) rules(mux *http.ServeMux) {
	type draft struct {
		Sender, Subject, Pattern, Action, To string
		Account                              int64
	}
	post(mux, "group", func(request draft) (any, error) {
		if request.Pattern != "" {
			return true, p.engine.SetPatternGroup(request.Sender, request.Pattern, request.To)
		}
		return true, p.engine.SetGroup(request.Sender, request.To)
	})
	post(mux, "pattern/preview", func(request draft) (any, error) {
		return p.engine.PreviewPattern(request.Sender, request.Subject, request.Pattern, request.Account)
	})
	post(mux, "pattern/make", func(request draft) (any, error) {
		return p.engine.MakePattern(request.Sender, request.Pattern, request.Action, request.Account)
	})
	post(mux, "sweep/preview", func(draft rules.SweepDraft) (any, error) { return p.engine.PreviewSweep(draft) })
	post(mux, "sweep/make", func(draft rules.SweepDraft) (any, error) { return p.engine.MakeSweep(draft) })
	post(mux, "sweep/remove", func(request struct{ ID int64 }) (any, error) { return true, p.engine.DeleteSweep(request.ID) })
	post(mux, "rule/make", func(timed rules.Timed) (any, error) { return p.engine.MakeTimed(timed) })
	post(mux, "rule/edit/preview", func(edit rules.RuleEdit) (any, error) { return p.engine.PreviewEdit(edit) })
	post(mux, "rule/edit", func(edit rules.RuleEdit) (any, error) { return p.engine.EditRule(edit) })
	post(mux, "rule/swap", func(swap rules.Swap) (any, error) { return p.engine.SwapRule(swap) })
	post(mux, "rule/all", func(request struct{ ID int64 }) (any, error) { return true, p.engine.WidenRule(request.ID) })
	post(mux, "rule/remove", func(request struct{ IDs []int64 }) (any, error) {
		for _, id := range request.IDs {
			if err := p.engine.DeleteRule(id); err != nil {
				return nil, err
			}
		}
		return true, nil
	})
	post(mux, "mark/remove", func(mark store.Mark) (any, error) { return true, p.engine.DeleteMark(mark) })
}

// groups changes the protected groups and their folders.
func (p *pageAPI) groups(mux *http.ServeMux) {
	post(mux, "builtin", func(request struct {
		Name string
		classify.Builtin
	}) (any, error) {
		return true, p.engine.SetBuiltin(request.Name, request.Builtin)
	})
	post(mux, "group/save", func(edit rules.GroupEdit) (any, error) { return p.engine.SaveGroup(edit) })
	post(mux, "group/remove", func(request struct{ Name string }) (any, error) { return true, p.engine.RemoveGroup(request.Name) })
	post(mux, "builtin/reset", func(request struct{ Name string }) (any, error) { return true, p.engine.ResetBuiltin(request.Name) })
	mux.HandleFunc("GET /api/shelve", func(w http.ResponseWriter, _ *http.Request) {
		shelves, err := p.engine.Shelves()
		reply(w, shelves, err)
	})
	post(mux, "shelve", func(request struct {
		Groups []shelves.Shelving
		Tidy   bool
	}) (any, error) {
		return p.engine.Shelve(request.Groups, request.Tidy)
	})
}

// accounts adds and changes accounts.
func (p *pageAPI) accounts(mux *http.ServeMux) {
	post(mux, "account/add", func(request struct {
		store.Account
		Password string `json:"password"`
	}) (any, error) {
		note, err := p.engine.AddAccount(request.Account, request.Password)
		return map[string]string{"note": note}, err
	})
	mux.HandleFunc("GET /api/account/{id}/folders", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		folders, err := p.engine.Folders(id)
		reply(w, folders, err)
	})
	mux.HandleFunc("GET /api/discover", func(w http.ResponseWriter, r *http.Request) {
		setup, err := discover.Discover(r.Context(), r.URL.Query().Get("address"))
		reply(w, setup, err)
	})
	post(mux, "account/name", func(request struct {
		ID   int64
		Name string
	}) (any, error) {
		return true, p.engine.RenameAccount(request.ID, request.Name)
	})
	post(mux, "account/folders", func(folders app.Folders) (any, error) { return true, p.engine.SetFolders(folders) })
	post(mux, "account/remove", func(request struct{ ID int64 }) (any, error) { return true, p.engine.RemoveAccount(request.ID) })
	post(mux, "account/sending", func(account store.Account) (any, error) { return true, p.engine.SetSending(account) })
}

// settings keeps the choices of the user.
func (p *pageAPI) settings(mux *http.ServeMux) {
	post(mux, "pref", func(request struct{ Name, Value string }) (any, error) {
		return true, p.engine.SetPref(request.Name, request.Value)
	})
	post(mux, "sites", func(request struct{ On bool }) (any, error) { return p.engine.SetSites(request.On) })
	mux.HandleFunc("GET /api/export", func(w http.ResponseWriter, _ *http.Request) {
		data, err := p.engine.Export()
		if err != nil {
			reply(w, nil, err)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": bundleName()}))
		w.Write(data)
	})
	post(mux, "import", func(request rules.Import) (any, error) { return p.engine.Import(request) })
}

// window is only for the page in the window of Sheaf.
func (p *pageAPI) window(mux *http.ServeMux) {
	post(mux, "window/export", func(struct{}) (any, error) {
		data, dataErr := p.engine.Export()
		dir, dirErr := p.desk.Folder()
		if err := errors.Join(dataErr, dirErr); err != nil {
			return nil, err
		}
		return saveFile(dir, mailbox.File{Name: bundleName(), Data: data})
	})
	post(mux, "window/news", func(request struct{ N int }) (any, error) {
		if p.desk.News != nil {
			p.desk.News(max(request.N, 0))
		}
		return true, nil
	})
	post(mux, "window/update", func(request struct{ Do string }) (any, error) { return p.desk.renew(p.engine, request.Do) })
	post(mux, "window/given", func(struct{}) (any, error) {
		if p.desk.Given == nil {
			return "", nil
		}
		return p.desk.Given(), nil
	})
	post(mux, "window/open", func(request struct{ URL string }) (any, error) {
		if !outside(request.URL) {
			return nil, errors.New("Cannot open this link")
		}
		p.desk.Open(request.URL)
		return true, nil
	})
	post(mux, "window/start", func(request struct{ On bool }) (any, error) {
		if p.desk.SetStart == nil {
			return nil, errors.New("Unknown setting")
		}
		return true, p.desk.SetStart(request.On)
	})
}

// windowFiles saves and prints, which a window cannot do like a browser.
func (p *pageAPI) windowFiles(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/window/print/{id}", func(w http.ResponseWriter, r *http.Request) {
		if item, body, ok := p.mail(w, r); ok && p.blocked(item, body) {
			http.Error(w, "not available", http.StatusForbidden)
		} else if ok {
			p.desk.Open(p.sign.paper(r.Host, r.PathValue("id"), r.URL.Query().Get("lang"), r.URL.Query().Has("images")))
			reply(w, true, nil)
		}
	})
	mux.HandleFunc("POST /api/window/save/{id}/{n}", func(w http.ResponseWriter, r *http.Request) {
		item, body, ok := p.mail(w, r)
		if !ok {
			return
		}
		count, err := strconv.Atoi(r.PathValue("n"))
		if err != nil || count < 0 || count >= len(body.Files) || p.blocked(item, body) {
			http.Error(w, "not available", http.StatusForbidden)
			return
		}
		dir, err := p.desk.Folder()
		if err != nil {
			reply(w, nil, err)
			return
		}
		name, err := saveFile(dir, body.Files[count])
		reply(w, name, err)
	})
}
