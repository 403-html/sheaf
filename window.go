//go:build desktop

package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/403-html/sheaf/internal/store"
	"github.com/403-html/sheaf/internal/web"
)

//go:embed desktop/icon.png
var iconPNG []byte

const hasWindow = true

const (
	appID    = "io.github._403_html.Sheaf" // the same name as the menu entry in desktop/
	appTitle = "Sheaf mail client"
)

const transferPage = "#settings%2Ftransfer"

func isBundle(name string) bool { return strings.EqualFold(filepath.Ext(name), ".sheaf") }

// readGiven returns the text of a .sheaf file. For another file, the page says that it is not one.
func readGiven(name string) string {
	if name == "" {
		return ""
	}
	if s, err := os.Stat(name); err != nil || !s.Mode().IsRegular() || s.Size() > 3e6 {
		return "-"
	}
	b, err := os.ReadFile(name)
	if err != nil || len(b) == 0 {
		return "-"
	}
	return string(b)
}

// newWindow makes the window. If Sheaf already has one, it shows that one and ends this program.
func newWindow(st *store.Store, desk *web.Desk, dir string, demo, hidden bool, given string) func(url string) error {
	var win *application.WebviewWindow
	page := "" // the address without the key
	show := func() {
		if win != nil {
			win.Show()
			win.UnMinimise()
			win.Focus()
		}
	}
	var file atomic.Value // the .sheaf file that waits for the page
	file.Store(readGiven(given))
	desk.Given = func() string { return file.Swap("").(string) }
	prefs := func() map[string]string {
		if p, err := st.Prefs(); err == nil {
			return p
		}
		return map[string]string{}
	}
	o := application.Options{Name: "Sheaf", Description: appTitle, Icon: iconPNG, Assets: application.AlphaAssets,
		Linux: application.LinuxOptions{ApplicationID: appID, DisableQuitOnLastWindowClosed: true}}
	o.Windows.DisableQuitOnLastWindowClosed = true
	// Windows keeps the cache of the window here. The demo has its own, so both can be open.
	o.Windows.WebviewUserDataPath = filepath.Join(dir, "window")
	if cache, err := os.UserCacheDir(); err == nil && !demo {
		o.Windows.WebviewUserDataPath = filepath.Join(cache, "sheaf", "window")
	}
	if demo {
		o.Linux.ApplicationID += ".Demo"
	} else {
		o.SingleInstance = &application.SingleInstanceOptions{UniqueID: appID, OnSecondInstanceLaunch: func(d application.SecondInstanceData) {
			show()
			if i := slices.IndexFunc(d.Args, isBundle); i >= 0 && page != "" {
				path := d.Args[i]
				if !filepath.IsAbs(path) {
					path = filepath.Join(d.WorkingDir, path)
				}
				file.Store(readGiven(path))
				win.SetURL(page + transferPage)
			}
		}}
	}
	app := application.New(o)
	if !demo {
		desk.Start = func() bool { on, err := app.Autostart.IsEnabled(); return err == nil && on }
		desk.SetStart = func(on bool) error {
			if !on {
				return app.Autostart.Disable()
			}
			return app.Autostart.EnableWithOptions(application.AutostartOptions{Identifier: appID, Arguments: []string{"-hidden"}})
		}
	}
	keepNew(app, desk, demo, func() bool { return prefs()["update"] == "1" })
	var round atomic.Int64 // a newer title stops the blinking of the older one
	desk.News = func(n int) {
		mine := round.Add(1)
		if win == nil {
			return
		}
		win.Flash(n > 0)
		if n == 0 {
			win.SetTitle(appTitle)
			return
		}
		title := fmt.Sprintf("(%d) %s", n, appTitle)
		win.SetTitle(title)
		go func() {
			for i := range 12 {
				time.Sleep(800 * time.Millisecond)
				if round.Load() != mine {
					return
				}
				win.SetTitle([]string{fmt.Sprintf("● (%d)", n), title}[i%2])
			}
		}()
	}
	var tray *application.SystemTray
	addTray := func() {
		if tray != nil {
			return
		}
		open, quit := "Open Sheaf", "Quit"
		if prefs()["lang"] == "pl" {
			open, quit = "Otwórz Sheaf", "Zakończ"
		}
		menu := app.NewMenu()
		menu.Add(open).OnClick(func(*application.Context) { show() })
		menu.Add(quit).OnClick(func(*application.Context) { app.Quit() })
		tray = app.SystemTray.New()
		tray.SetIcon(iconPNG).SetMenu(menu).OnClick(show)
		tray.SetTooltip(appTitle)
	}
	return func(url string) error {
		page = url[:strings.Index(url, "?")]
		wide, high, full := 1400, 900, ""
		fmt.Sscanf(prefs()["frame"], "%dx%d%s", &wide, &high, &full)
		start := url + "&window"
		if given != "" {
			start += transferPage
		}
		w := application.WebviewWindowOptions{Name: "main", Title: appTitle, URL: start, Width: max(wide, 480), Height: max(high, 360), MinWidth: 480, MinHeight: 360,
			Hidden: hidden, ZoomControlEnabled: true, BackgroundColour: application.NewRGB(27, 28, 29)}
		w.Linux.Icon = iconPNG
		if full != "" {
			w.StartState = application.WindowStateMaximised
		}
		win = app.Window.NewWithOptions(w)
		win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			wide, high := win.Size()
			frame := fmt.Sprintf("%dx%d", wide, high)
			if win.IsMaximised() {
				frame = fmt.Sprintf("%dx%dm", w.Width, w.Height)
			}
			_ = st.SetPref("frame", frame)
			if prefs()["keep"] != "1" {
				app.Quit()
				return
			}
			e.Cancel()
			addTray()
			win.Hide()
		})
		if hidden {
			addTray()
		}
		if runtime.GOOS == "darwin" {
			app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) { show() })
		}
		return app.Run()
	}
}
