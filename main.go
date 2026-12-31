// Sheaf groups look-alike mail and archives what you approve.
package main

import (
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/zalando/go-keyring"

	"github.com/403-html/sheaf/internal/app"
	"github.com/403-html/sheaf/internal/demo"
	"github.com/403-html/sheaf/internal/store"
	"github.com/403-html/sheaf/internal/web"
)

// version comes from tools/desktop.
var version = "dev"

const (
	service  = "sheaf"
	homePort = 8425 // always the same, so a bookmark works
)

// systemKeyring uses GNOME Keyring or KWallet, macOS Keychain, or Windows Credential Manager.
type systemKeyring struct{}

func (systemKeyring) Get(k string) (string, error) { return keyring.Get(service, k) }
func (systemKeyring) Set(k, v string) error        { return keyring.Set(service, k, v) }
func (systemKeyring) Delete(k string) error        { return keyring.Delete(service, k) }

type demoSecrets struct{}

func (demoSecrets) Get(string) (string, error) { return demo.Password, nil }
func (demoSecrets) Set(string, string) error   { return nil }
func (demoSecrets) Delete(string) error        { return nil }

func main() {
	updater.HandleHelperMode() // after an update, this start only swaps the program. It must not touch the mail or the keyring
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "sheaf:", err)
		os.Exit(1)
	}
}

func run() error {
	port := flag.Int("port", homePort, "port of the local page (0 picks a free one; demo always does)")
	noOpen := flag.Bool("no-open", false, "only start the server of the page, for tests")
	hidden := flag.Bool("hidden", false, "start in the background, without showing the window")
	showVersion := flag.Bool("version", false, "print the version")
	licenses := flag.Bool("licenses", false, "print the licenses of the software inside Sheaf")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: sheaf [flags] [scan|demo] [file.sheaf]\n\n  (none)  open the app\n  scan    scan all accounts and apply approved rules, without the app\n  demo    open the app with made-up mail\n\nFlags:")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *showVersion {
		fmt.Println("sheaf", version)
		return nil
	}
	if *licenses {
		fmt.Println(web.Licenses)
		return nil
	}
	cmd := flag.Arg(0)
	args, given := flag.Args(), ""
	if n := len(args); n > 0 && strings.EqualFold(filepath.Ext(args[n-1]), ".sheaf") {
		args, given = args[:n-1], args[n-1]
		cmd = strings.Join(args, " ") // "" or "demo"
	}
	if len(args) > 1 || cmd != "" && cmd != "scan" && cmd != "demo" {
		flag.Usage()
		os.Exit(2)
	}
	isDemo := cmd == "demo"

	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dir = filepath.Join(dir, service)
	if isDemo {
		if dir, err = os.MkdirTemp("", "sheaf-demo-"); err != nil {
			return err
		}
		defer os.RemoveAll(dir)
	}
	st, err := store.Open(filepath.Join(dir, "sheaf.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	var sec app.Secrets = systemKeyring{}
	if isDemo {
		sec = demoSecrets{}
		if err := startDemo(st); err != nil {
			return err
		}
	}
	a := app.New(st, sec, isDemo)
	defer a.Flush()
	if isDemo {
		a.KeepSites("", "bad-parcel.example")
	} else {
		a.KeepSites(filepath.Join(dir, "dangerous-sites.txt"))
	}

	if cmd == "scan" {
		res, err := a.Scan()
		if err != nil {
			return err
		}
		fmt.Printf("%d new, %d archived, %d in spam\n", res.New, res.Archived, res.Spam)
		for _, e := range res.Errors {
			fmt.Fprintln(os.Stderr, e)
		}
		if len(res.Errors) > 0 {
			return fmt.Errorf("%d account errors", len(res.Errors))
		}
		return nil
	}

	token := rand.Text()
	if isDemo {
		if *port == homePort {
			*port = 0
		}
	} else if token, err = pageKey(); err != nil {
		return err
	}
	desk := &web.Desk{Open: openBrowser, Folder: downloads, Tell: a.Tell, Ready: func() { fmt.Println("Window ready") }}
	var show func(string) error
	if hasWindow && !*noOpen {
		show = newWindow(st, desk, dir, isDemo, *hidden, given)
	}
	srv, err := web.New(a, *port, token, isDemo, desk)
	if err != nil {
		if !running(*port) {
			return fmt.Errorf("%w\nAnother program uses this port. Choose one: sheaf -port 8500", err)
		}
		url := fmt.Sprintf("http://127.0.0.1:%d/?t=%s", *port, token)
		if show != nil {
			return show(url)
		}
		fmt.Println("Sheaf already runs. Open", url)
		if !*noOpen {
			openBrowser(url)
		}
		return nil
	}
	fmt.Println("Open", srv.URL)
	fmt.Println("Press Ctrl+C to stop.")
	if show != nil {
		go srv.Serve()
		defer srv.Close()
		return show(srv.URL)
	}
	if !*noOpen {
		openBrowser(srv.URL)
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve() }()
	select {
	case <-stop:
		return srv.Close()
	case err := <-failed:
		return err
	}
}

// pageKey returns the key of the page. The keyring keeps it, so the link stays the same.
func pageKey() (string, error) {
	const name = "page-key"
	k, err := keyring.Get(service, name)
	if err == nil && k != "" {
		return k, nil
	}
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return "", fmt.Errorf("cannot read the system keyring: %w", err)
	}
	k = rand.Text()
	return k, keyring.Set(service, name, k)
}

// running reports whether Sheaf already uses the port. It does not send the key.
func running(port int) bool {
	r, err := (&http.Client{Timeout: 2 * time.Second}).Get(fmt.Sprintf("http://127.0.0.1:%d/", port))
	if err != nil {
		return false
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 200))
	return strings.TrimSpace(string(b)) == web.NoLink
}

func startDemo(st *store.Store) error {
	s, err := demo.Start(imap.CapMove, imap.CapUIDPlus)
	if err != nil {
		return err
	}
	smtp, err := demo.StartSMTP()
	if err != nil {
		return err
	}
	if err := demo.Fill(s); err != nil {
		return err
	}
	for _, ac := range []store.Account{{Name: "Work", Kind: "work", Username: "work@demo"}, {Name: "Private", Kind: "private", Username: "private@demo"}} {
		ac.Host, ac.Port, ac.Security = "127.0.0.1", s.Port, "tls"
		if err := st.AddAccount(&ac); err != nil {
			return err
		}
		ac.SMTPHost, ac.SMTPPort, ac.SMTPSecurity, ac.FromName, ac.FromAddr = "127.0.0.1", smtp.Port, "tls", "Demo", ac.Kind+"@demo.example"
		if err := st.SetSending(ac); err != nil {
			return err
		}
	}
	return nil
}

// downloads is the folder where browsers save files too.
func downloads() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "linux" {
		if b, err := exec.Command("xdg-user-dir", "DOWNLOAD").Output(); err == nil && filepath.IsAbs(strings.TrimSpace(string(b))) {
			home = strings.TrimSpace(string(b))
			return home, os.MkdirAll(home, 0o755)
		}
	}
	dir := filepath.Join(home, "Downloads")
	return dir, os.MkdirAll(dir, 0o755)
}

func openBrowser(url string) {
	name, args := "xdg-open", []string{url}
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	}
	c := exec.Command(name, args...)
	if c.Start() == nil {
		go c.Wait()
	}
}
