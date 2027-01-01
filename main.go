// Sheaf groups look-alike mail and archives what you approve.
package main

import (
	"context"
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
	"slices"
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

// main only connects the program to the system.
// uncovered: a test cannot end its own process
func main() {
	updater.HandleHelperMode() // after an update, this start only swaps the program. It must not touch the mail or the keyring
	err := run(context.Background(), os.Args[1:], os.Stdout)
	if errors.Is(err, errUsage) {
		os.Exit(badUsage)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "sheaf:", err)
		os.Exit(1)
	}
}

// start says how the user started Sheaf.
type start struct {
	command        string // "" opens the app, "scan" has no page, "demo" has made-up mail
	given          string // a .sheaf file to import
	port           int
	noOpen, hidden bool
	out            io.Writer
}

const badUsage = 2 // the exit code for a wrong command line

// errUsage means that the help text is already on the screen.
var errUsage = errors.New("wrong command line")

// readStart reads the command line. The text is set if the user only asks for it.
func readStart(args []string, out io.Writer) (now start, text string, err error) {
	now.out = out
	flags := flag.NewFlagSet(service, flag.ContinueOnError)
	flags.IntVar(&now.port, "port", homePort, "port of the local page (0 picks a free one; demo always does)")
	flags.BoolVar(&now.noOpen, "no-open", false, "only start the server of the page, for tests")
	flags.BoolVar(&now.hidden, "hidden", false, "start in the background, without showing the window")
	showVersion := flags.Bool("version", false, "print the version")
	licenses := flags.Bool("licenses", false, "print the licenses of the software inside Sheaf")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: sheaf [flags] [scan|demo] [file.sheaf]\n\n  (none)  open the app\n  scan    scan all accounts and apply approved rules, without the app\n  demo    open the app with made-up mail\n\nFlags:")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return now, "", err
	} else if err != nil {
		return now, "", errUsage
	}
	if *showVersion {
		return now, "sheaf " + version, nil
	}
	if *licenses {
		return now, web.Licenses, nil
	}
	args = flags.Args()
	if count := len(args); count > 0 && strings.EqualFold(filepath.Ext(args[count-1]), ".sheaf") {
		args, now.given = args[:count-1], args[count-1]
	}
	now.command = strings.Join(args, " ")
	if !slices.Contains([]string{"", "scan", "demo"}, now.command) {
		flags.Usage()
		return now, "", errUsage
	}
	return now, "", nil
}

func (s start) isDemo() bool { return s.command == "demo" }

// run ends when the user stops Sheaf, or when ctx does.
func run(ctx context.Context, args []string, out io.Writer) error {
	now, text, err := readStart(args, out)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	if text != "" {
		fmt.Fprintln(out, text)
		return nil
	}
	dir, err := dataDir(now)
	if err != nil {
		return err
	}
	if now.isDemo() {
		defer func() { _ = os.RemoveAll(dir) }() // the system cleans its temporary folder too
	}
	storage, err := store.Open(filepath.Join(dir, "sheaf.db"))
	if err != nil {
		return err
	}
	defer storage.Close()
	engine, err := newEngine(now, storage, dir)
	if err != nil {
		return err
	}
	defer engine.Flush()
	if now.command == "scan" {
		return scanOnce(engine, out)
	}
	return openPage(ctx, now, engine, storage, dir)
}

func dataDir(now start) (string, error) {
	if now.isDemo() {
		return os.MkdirTemp("", "sheaf-demo-")
	}
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, service), err
}

func newEngine(now start, storage *store.Store, dir string) (*app.App, error) {
	if !now.isDemo() {
		engine := app.New(storage, systemKeyring{}, false)
		engine.KeepSites(filepath.Join(dir, "dangerous-sites.txt"))
		return engine, nil
	}
	if err := startDemo(storage); err != nil {
		return nil, err
	}
	engine := app.New(storage, demoSecrets{}, true)
	engine.KeepSites("", "bad-parcel.example")
	return engine, nil
}

func scanOnce(engine *app.App, out io.Writer) error {
	res, err := engine.Scan()
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%d new, %d archived, %d in spam\n", res.New, res.Archived, res.Spam)
	for _, entry := range res.Errors {
		fmt.Fprintln(os.Stderr, entry)
	}
	if len(res.Errors) > 0 {
		return fmt.Errorf("%d account errors", len(res.Errors))
	}
	return nil
}

// openPage starts the server of the page and shows it. It returns when the user ends Sheaf.
func openPage(ctx context.Context, now start, engine *app.App, storage *store.Store, dir string) error {
	token, err := rand.Text(), error(nil)
	if now.isDemo() && now.port == homePort {
		now.port = 0
	}
	if !now.isDemo() {
		if token, err = pageKey(); err != nil {
			return err
		}
	}
	desk := &web.Desk{Open: openBrowser, Folder: downloads, Tell: engine.Tell}
	show := func(url string) error {
		if !now.noOpen {
			openBrowser(url)
		}
		return nil
	}
	inWindow := hasWindow && !now.noOpen
	if inWindow { // uncovered: the tests have no window
		show = inNewWindow(now, storage, desk, dir)
	}
	srv, err := web.New(engine, now.port, token, now.isDemo(), desk)
	if err != nil {
		if !running(now.port) {
			return fmt.Errorf("%w\nAnother program uses this port. Choose one: sheaf -port 8500", err)
		}
		url := fmt.Sprintf("http://127.0.0.1:%d/?t=%s", now.port, token)
		if !inWindow {
			fmt.Fprintln(now.out, "Sheaf already runs. Open", url)
		}
		return show(url)
	}
	fmt.Fprintln(now.out, "Open", srv.URL)
	fmt.Fprintln(now.out, "Press Ctrl+C to stop.")
	if inWindow { // uncovered: the tests have no window
		return serveWindow(srv, show)
	}
	if err := show(srv.URL); err != nil {
		return err
	}
	return serveUntilStop(ctx, srv)
}

// inNewWindow shows a page in the window of Sheaf.
// uncovered: the tests have no window
func inNewWindow(now start, storage *store.Store, desk *web.Desk, dir string) func(string) error {
	desk.Ready = func() { fmt.Fprintln(now.out, "Window ready") }
	return newWindow(now, storage, desk, dir)
}

// serveWindow ends when the user quits in the window.
// uncovered: the tests have no window
func serveWindow(srv *web.Server, show func(string) error) error {
	go func() {
		if err := srv.Serve(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Print("server: ", err)
		}
	}()
	defer srv.Close()
	return show(srv.URL)
}

// serveUntilStop ends with Ctrl+C, or when the system asks for it.
func serveUntilStop(ctx context.Context, srv *web.Server) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve() }()
	select {
	case <-ctx.Done():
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

// opener is the command that opens a link on a system.
func opener(system, url string) []string {
	switch system {
	case "darwin":
		return []string{"open", url}
	case "windows":
		return []string{"rundll32", "url.dll,FileProtocolHandler", url}
	}
	return []string{"xdg-open", url}
}

func openBrowser(url string) {
	words := opener(runtime.GOOS, url)
	command := exec.Command(words[0], words[1:]...)
	if command.Start() == nil {
		go func() { _ = command.Wait() }() // only frees the process
	}
}
