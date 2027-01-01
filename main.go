// Sheaf groups look-alike mail and archives what you approve.
package main

import (
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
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

const (
	maxAnswer = 200 // bytes, enough to know the answer of Sheaf
)

// version comes from tools/desktop.
var version = "dev"

const (
	service  = "sheaf"
	homePort = 8425 // always the same, so a bookmark works
)

// systemKeyring uses GNOME Keyring or KWallet, macOS Keychain, or Windows Credential Manager.
type systemKeyring struct{}

func (systemKeyring) Get(key string) (string, error) { return keyring.Get(service, key) }
func (systemKeyring) Set(key, value string) error    { return keyring.Set(service, key, value) }
func (systemKeyring) Delete(key string) error        { return keyring.Delete(service, key) }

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
	if count := len(args); count > 0 && strings.EqualFold(filepath.Ext(args[count-1]), ".sheaf") {
		args, given = args[:count-1], args[count-1]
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
		defer func() { _ = os.RemoveAll(dir) }() // the system cleans its temporary folder too
	}
	storage, err := store.Open(filepath.Join(dir, "sheaf.db"))
	if err != nil {
		return err
	}
	defer storage.Close()
	var sec app.Secrets = systemKeyring{}
	if isDemo {
		sec = demoSecrets{}
		if err := startDemo(storage); err != nil {
			return err
		}
	}
	engine := app.New(storage, sec, isDemo)
	defer engine.Flush()
	if isDemo {
		engine.KeepSites("", "bad-parcel.example")
	} else {
		engine.KeepSites(filepath.Join(dir, "dangerous-sites.txt"))
	}

	if cmd == "scan" {
		res, err := engine.Scan()
		if err != nil {
			return err
		}
		fmt.Printf("%d new, %d archived, %d in spam\n", res.New, res.Archived, res.Spam)
		for _, entry := range res.Errors {
			fmt.Fprintln(os.Stderr, entry)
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
	desk := &web.Desk{Open: openBrowser, Folder: downloads, Tell: engine.Tell, Ready: func() { fmt.Println("Window ready") }}
	var show func(string) error
	if hasWindow && !*noOpen {
		show = newWindow(storage, desk, dir, isDemo, *hidden, given)
	}
	srv, err := web.New(engine, *port, token, isDemo, desk)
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
		go func() {
			if err := srv.Serve(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Print("server: ", err)
			}
		}()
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
	key, err := keyring.Get(service, name)
	if err == nil && key != "" {
		return key, nil
	}
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return "", fmt.Errorf("cannot read the system keyring: %w", err)
	}
	key = rand.Text()
	return key, keyring.Set(service, name, key)
}

// running reports whether Sheaf already uses the port. It does not send the key.
func running(port int) bool {
	answer, err := (&http.Client{Timeout: 2 * time.Second}).Get(fmt.Sprintf("http://127.0.0.1:%d/", port))
	if err != nil {
		return false
	}
	defer answer.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(answer.Body, maxAnswer))
	return strings.TrimSpace(string(data)) == web.NoLink
}

func startDemo(storage *store.Store) error {
	server, err := demo.Start(imap.CapMove, imap.CapUIDPlus)
	if err != nil {
		return err
	}
	smtp, err := demo.StartSMTP()
	if err != nil {
		return err
	}
	if err := demo.Fill(server); err != nil {
		return err
	}
	for _, account := range []store.Account{{Name: "Work", Kind: "work", Username: "work@demo"}, {Name: "Private", Kind: "private", Username: "private@demo"}} {
		account.Host, account.Port, account.Security = "127.0.0.1", server.Port, "tls"
		if err := storage.AddAccount(&account); err != nil {
			return err
		}
		account.SMTPHost, account.SMTPPort, account.SMTPSecurity, account.FromName, account.FromAddr = "127.0.0.1", smtp.Port, "tls", "Demo", account.Kind+"@demo.example"
		if err := storage.SetSending(account); err != nil {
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
		if data, err := exec.Command("xdg-user-dir", "DOWNLOAD").Output(); err == nil && filepath.IsAbs(strings.TrimSpace(string(data))) {
			home = strings.TrimSpace(string(data))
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
	command := exec.Command(name, args...)
	if command.Start() == nil {
		go func() { _ = command.Wait() }() // only frees the process
	}
}
