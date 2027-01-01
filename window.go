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

// mainWindow is the one window of Sheaf, with what the system needs to know about it.
type mainWindow struct {
	now     start
	storage *store.Store
	app     *application.App
	win     *application.WebviewWindow // nil until the page has an address
	tray    *application.SystemTray    // nil until Sheaf runs in the background
	page    string                     // the address without the key
	file    atomic.Value               // the .sheaf file that waits for the page
	round   atomic.Int64               // a newer title stops the blinking of the older one
}

// newWindow makes the window. If Sheaf already has one, it shows that one and ends this program.
func newWindow(now start, storage *store.Store, desk *web.Desk, dir string) func(url string) error {
	window := &mainWindow{now: now, storage: storage}
	window.file.Store(readGiven(now.given))
	window.app = application.New(window.options(dir))
	desk.Given = func() string { return window.file.Swap("").(string) }
	desk.News = window.tellNews
	if !now.isDemo() {
		desk.Start = func() bool { isOn, err := window.app.Autostart.IsEnabled(); return err == nil && isOn }
		desk.SetStart = window.setAutostart
	}
	keepNew(window.app, desk, now.isDemo(), func() bool { return window.prefs()["update"] == "1" })
	return window.open
}

func (m *mainWindow) prefs() map[string]string {
	if settings, err := m.storage.Prefs(); err == nil {
		return settings
	}
	return map[string]string{}
}

func (m *mainWindow) show() {
	if m.win != nil {
		m.win.Show()
		m.win.UnMinimise()
		m.win.Focus()
	}
}

func (m *mainWindow) options(dir string) application.Options {
	options := application.Options{Name: "Sheaf", Description: appTitle, Icon: iconPNG, Assets: application.AlphaAssets,
		Linux: application.LinuxOptions{ApplicationID: appID, DisableQuitOnLastWindowClosed: true}}
	options.Windows.DisableQuitOnLastWindowClosed = true
	// Windows keeps the cache of the window here. The demo has its own, so both can be open.
	options.Windows.WebviewUserDataPath = filepath.Join(dir, "window")
	if m.now.isDemo() {
		options.Linux.ApplicationID += ".Demo"
		return options
	}
	if cache, err := os.UserCacheDir(); err == nil {
		options.Windows.WebviewUserDataPath = filepath.Join(cache, "sheaf", "window")
	}
	options.SingleInstance = &application.SingleInstanceOptions{UniqueID: appID, OnSecondInstanceLaunch: m.startedAgain}
	return options
}

// startedAgain runs when the user starts Sheaf a second time, maybe with a file.
func (m *mainWindow) startedAgain(second application.SecondInstanceData) {
	m.show()
	i := slices.IndexFunc(second.Args, isBundle)
	if i < 0 || m.page == "" {
		return
	}
	path := second.Args[i]
	if !filepath.IsAbs(path) {
		path = filepath.Join(second.WorkingDir, path)
	}
	m.file.Store(readGiven(path))
	m.win.SetURL(m.page + transferPage)
}

func (m *mainWindow) setAutostart(isOn bool) error {
	if !isOn {
		return m.app.Autostart.Disable()
	}
	return m.app.Autostart.EnableWithOptions(application.AutostartOptions{Identifier: appID, Arguments: []string{"-hidden"}})
}

// tellNews shows the number of new mails in the title, which blinks for some seconds.
func (m *mainWindow) tellNews(count int) {
	mine := m.round.Add(1)
	if m.win == nil {
		return
	}
	m.win.Flash(count > 0)
	if count == 0 {
		m.win.SetTitle(appTitle)
		return
	}
	title := fmt.Sprintf("(%d) %s", count, appTitle)
	m.win.SetTitle(title)
	go func() {
		for i := range blinks {
			time.Sleep(blinkTime)
			if m.round.Load() != mine {
				return
			}
			m.win.SetTitle([]string{fmt.Sprintf("● (%d)", count), title}[i%2])
		}
	}()
}

func (m *mainWindow) addTray() {
	if m.tray != nil {
		return
	}
	open, quit := "Open Sheaf", "Quit"
	if m.prefs()["lang"] == "pl" {
		open, quit = "Otwórz Sheaf", "Zakończ"
	}
	menu := m.app.NewMenu()
	menu.Add(open).OnClick(func(*application.Context) { m.show() })
	menu.Add(quit).OnClick(func(*application.Context) { m.app.Quit() })
	m.tray = m.app.SystemTray.New()
	m.tray.SetIcon(iconPNG).SetMenu(menu).OnClick(m.show)
	m.tray.SetTooltip(appTitle)
}

// open shows the page and returns when the user ends Sheaf.
func (m *mainWindow) open(url string) error {
	m.page, _, _ = strings.Cut(url, "?")
	wide, high, full := 1400, 900, ""
	_, _ = fmt.Sscanf(m.prefs()["frame"], "%dx%d%s", &wide, &high, &full)
	address := url + "&window"
	if m.now.given != "" {
		address += transferPage
	}
	options := application.WebviewWindowOptions{Name: "main", Title: appTitle, URL: address, Width: max(wide, leastWide), Height: max(high, leastHigh), MinWidth: leastWide, MinHeight: leastHigh,
		Hidden: m.now.hidden, ZoomControlEnabled: true, BackgroundColour: application.NewRGB(27, 28, 29)} //nolint:mnd // the background color of the page
	options.Linux.Icon = iconPNG
	if full != "" {
		options.StartState = application.WindowStateMaximised
	}
	m.win = m.app.Window.NewWithOptions(options)
	m.win.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		wide, high := m.win.Size()
		frame := fmt.Sprintf("%dx%d", wide, high)
		if m.win.IsMaximised() {
			frame = fmt.Sprintf("%dx%dm", options.Width, options.Height)
		}
		_ = m.storage.SetPref("frame", frame) // else the next window has the old size
		if m.prefs()["keep"] != "1" {
			m.app.Quit()
			return
		}
		event.Cancel()
		m.addTray()
		m.win.Hide()
	})
	if m.now.hidden {
		m.addTray()
	}
	if runtime.GOOS == "darwin" {
		m.app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) { m.show() })
	}
	return m.app.Run()
}
