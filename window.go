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

const (
	maxBundle = 3e6 // bytes, the same as in transfer.js
	leastWide = 480
	leastHigh = 360
	blinks    = 12
	blinkTime = 800 * time.Millisecond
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
	if info, err := os.Stat(name); err != nil || !info.Mode().IsRegular() || info.Size() > maxBundle {
		return "-"
	}
	data, err := os.ReadFile(name)
	if err != nil || len(data) == 0 {
		return "-"
	}
	return string(data)
}

// newWindow makes the window. If Sheaf already has one, it shows that one and ends this program.
func newWindow(storage *store.Store, desk *web.Desk, dir string, demo, hidden bool, given string) func(url string) error {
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
		if settings, err := storage.Prefs(); err == nil {
			return settings
		}
		return map[string]string{}
	}
	options := application.Options{Name: "Sheaf", Description: appTitle, Icon: iconPNG, Assets: application.AlphaAssets,
		Linux: application.LinuxOptions{ApplicationID: appID, DisableQuitOnLastWindowClosed: true}}
	options.Windows.DisableQuitOnLastWindowClosed = true
	// Windows keeps the cache of the window here. The demo has its own, so both can be open.
	options.Windows.WebviewUserDataPath = filepath.Join(dir, "window")
	if cache, err := os.UserCacheDir(); err == nil && !demo {
		options.Windows.WebviewUserDataPath = filepath.Join(cache, "sheaf", "window")
	}
	if demo {
		options.Linux.ApplicationID += ".Demo"
	} else {
		options.SingleInstance = &application.SingleInstanceOptions{UniqueID: appID, OnSecondInstanceLaunch: func(second application.SecondInstanceData) {
			show()
			if i := slices.IndexFunc(second.Args, isBundle); i >= 0 && page != "" {
				path := second.Args[i]
				if !filepath.IsAbs(path) {
					path = filepath.Join(second.WorkingDir, path)
				}
				file.Store(readGiven(path))
				win.SetURL(page + transferPage)
			}
		}}
	}
	app := application.New(options)
	if !demo {
		desk.Start = func() bool { isOn, err := app.Autostart.IsEnabled(); return err == nil && isOn }
		desk.SetStart = func(isOn bool) error {
			if !isOn {
				return app.Autostart.Disable()
			}
			return app.Autostart.EnableWithOptions(application.AutostartOptions{Identifier: appID, Arguments: []string{"-hidden"}})
		}
	}
	keepNew(app, desk, demo, func() bool { return prefs()["update"] == "1" })
	var round atomic.Int64 // a newer title stops the blinking of the older one
	desk.News = func(count int) {
		mine := round.Add(1)
		if win == nil {
			return
		}
		win.Flash(count > 0)
		if count == 0 {
			win.SetTitle(appTitle)
			return
		}
		title := fmt.Sprintf("(%d) %s", count, appTitle)
		win.SetTitle(title)
		go func() {
			for i := range blinks {
				time.Sleep(blinkTime)
				if round.Load() != mine {
					return
				}
				win.SetTitle([]string{fmt.Sprintf("● (%d)", count), title}[i%2])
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
		page, _, _ = strings.Cut(url, "?")
		wide, high, full := 1400, 900, ""
		_, _ = fmt.Sscanf(prefs()["frame"], "%dx%d%s", &wide, &high, &full)
		start := url + "&window"
		if given != "" {
			start += transferPage
		}
		window := application.WebviewWindowOptions{Name: "main", Title: appTitle, URL: start, Width: max(wide, leastWide), Height: max(high, leastHigh), MinWidth: leastWide, MinHeight: leastHigh,
			Hidden: hidden, ZoomControlEnabled: true, BackgroundColour: application.NewRGB(27, 28, 29)} //nolint:mnd // the background color of the page
		window.Linux.Icon = iconPNG
		if full != "" {
			window.StartState = application.WindowStateMaximised
		}
		win = app.Window.NewWithOptions(window)
		win.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
			wide, high := win.Size()
			frame := fmt.Sprintf("%dx%d", wide, high)
			if win.IsMaximised() {
				frame = fmt.Sprintf("%dx%dm", window.Width, window.Height)
			}
			_ = storage.SetPref("frame", frame)
			if prefs()["keep"] != "1" {
				app.Quit()
				return
			}
			event.Cancel()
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
