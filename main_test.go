package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/403-html/sheaf/internal/app"
	"github.com/403-html/sheaf/internal/store"
	"github.com/403-html/sheaf/internal/web"
)

// alone gives the test its own home folder, keyring and programs, so nothing of the user changes.
func alone(t *testing.T) (home, tools string) {
	t.Helper()
	home, tools = t.TempDir(), t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "AppData", "USERPROFILE"} {
		t.Setenv(name, home)
	}
	t.Setenv("PATH", tools)
	keyring.MockInit()
	return home, tools
}

// tool makes a small program that writes its arguments to a file.
func tool(t *testing.T, tools, name, answer string) (log string) {
	t.Helper()
	log = filepath.Join(tools, name+".log")
	text := fmt.Sprintf("#!/bin/sh\necho \"$@\" > %q\necho %q\n", log, answer)
	if err := os.WriteFile(filepath.Join(tools, name), []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
	return log
}

func waitFor(t *testing.T, log string) string {
	t.Helper()
	for range 100 {
		if text, err := os.ReadFile(log); err == nil && len(text) > 0 {
			return strings.TrimSpace(string(text))
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("no file", log)
	return ""
}

func TestReadStart(t *testing.T) {
	for line, want := range map[string]start{
		"":                       {port: homePort},
		"-port 5 -no-open demo":  {command: "demo", port: 5, noOpen: true},
		"-hidden scan":           {command: "scan", port: homePort, hidden: true},
		"/home/a/Rules.SHEAF":    {given: "/home/a/Rules.SHEAF", port: homePort},
		"demo /home/a/one.sheaf": {command: "demo", given: "/home/a/one.sheaf", port: homePort},
	} {
		if now, text, err := readStart(strings.Fields(line), nil); now != want || text != "" || err != nil {
			t.Errorf("%q: %+v %q %v", line, now, text, err)
		}
	}
	for _, line := range []string{"burn", "scan demo", "one.sheaf scan", "-port x", "-nothing"} {
		if _, _, err := readStart(strings.Fields(line), nil); !errors.Is(err, errUsage) {
			t.Errorf("%q: %v", line, err)
		}
	}
}

func TestOnlyText(t *testing.T) {
	alone(t)
	for line, want := range map[string]string{"-version": "sheaf dev\n", "-licenses": web.Licenses + "\n", "-help": ""} {
		out := strings.Builder{}
		if err := run(t.Context(), []string{line}, &out); err != nil || out.String() != want {
			t.Errorf("%s: %.50q %v", line, out.String(), err)
		}
	}
	if err := run(t.Context(), []string{"burn"}, io.Discard); !errors.Is(err, errUsage) {
		t.Error(err)
	}
}

func TestScanCommand(t *testing.T) {
	home, _ := alone(t)
	out := strings.Builder{}
	if err := run(t.Context(), []string{"scan"}, &out); err != nil || out.String() != "0 new, 0 archived, 0 in spam\n" {
		t.Fatal(out.String(), err)
	}
	dir, err := dataDir(start{})
	if err != nil || !strings.HasPrefix(dir, home) {
		t.Fatal("the test must not use the real folder", dir, err)
	}
	storage, err := store.Open(filepath.Join(dir, "sheaf.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.AddAccount(&store.Account{Name: "Work", Kind: "work", Host: "127.0.0.1", Port: 1, Security: "tls", Username: "me"}); err != nil {
		t.Fatal(err)
	}
	storage.Close()
	if err := run(t.Context(), []string{"scan"}, io.Discard); err == nil || err.Error() != "1 account errors" {
		t.Error(err)
	}
}

// page runs Sheaf until the test ends, and gives the link that it prints.
func page(t *testing.T, args ...string) (link string, stop func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	reader, writer := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- run(ctx, args, writer); writer.Close() }()
	if _, err := fmt.Fscanf(reader, "Open %s\n", &link); err != nil {
		t.Fatal(err, <-done)
	}
	go func() { _, _ = io.Copy(io.Discard, reader) }()
	return link, func() error { cancel(); return <-done }
}

func TestDemoCommand(t *testing.T) {
	_, tools := alone(t)
	log := tool(t, tools, "xdg-open", "")
	t.Setenv("TMPDIR", t.TempDir())
	link, stop := page(t, "demo")
	if strings.Contains(link, fmt.Sprint(homePort)) {
		t.Error("the demo must not take the port of the app", link)
	}
	if runtime.GOOS == "linux" {
		if got := waitFor(t, log); got != link {
			t.Error("the browser opens", got)
		}
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := (&http.Client{Jar: jar}).Get(link)
	if err != nil {
		t.Fatal(err)
	}
	answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		t.Error(answer.Status)
	}
	if err := stop(); err != nil {
		t.Error(err)
	}
	if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "sheaf-demo-*")); len(left) != 0 {
		t.Error("the made-up mail stays", left)
	}
}

// The second start finds the first one, and shows the same page.
func TestStartTwoTimes(t *testing.T) {
	alone(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := fmt.Sprint(listener.Addr().(*net.TCPAddr).Port)
	if err := run(t.Context(), []string{"-no-open", "-port", port}, io.Discard); err == nil || !strings.Contains(err.Error(), "Another program uses this port") {
		t.Error(err)
	}
	listener.Close()
	link, stop := page(t, "-no-open", "-port", port)
	out := strings.Builder{}
	if err := run(t.Context(), []string{"-no-open", "-port", port}, &out); err != nil || out.String() != "Sheaf already runs. Open "+link+"\n" {
		t.Errorf("%q, not %q: %v", out.String(), link, err)
	}
	if err := stop(); err != nil {
		t.Error(err)
	}
	if running(1) {
		t.Error("nothing is there")
	}
}

func TestPageKey(t *testing.T) {
	alone(t)
	first, err := pageKey()
	if err != nil || len(first) < 20 {
		t.Fatal(first, err)
	}
	if again, err := pageKey(); err != nil || again != first {
		t.Error("the link must stay the same", again, err)
	}
	keyring.MockInitWithError(errors.New("locked"))
	if _, err := pageKey(); err == nil || !strings.Contains(err.Error(), "cannot read the system keyring: locked") {
		t.Error(err)
	}
	if err := run(t.Context(), []string{"-no-open", "-port", "0"}, io.Discard); err == nil {
		t.Error("no page without a key")
	}
}

func TestSecrets(t *testing.T) {
	alone(t)
	system := systemKeyring{}
	if err := system.Set("a", "b"); err != nil {
		t.Fatal(err)
	}
	if got, err := system.Get("a"); got != "b" || err != nil {
		t.Error(got, err)
	}
	if err := system.Delete("a"); err != nil {
		t.Error(err)
	}
	if _, err := system.Get("a"); err == nil {
		t.Error("the password is still there")
	}
	made := demoSecrets{}
	if err := errors.Join(made.Set("a", "b"), made.Delete("a")); err != nil {
		t.Error(err)
	}
	if got, _ := made.Get("a"); got != "demo" {
		t.Error("the demo keeps its own password", got)
	}
}

func TestDownloads(t *testing.T) {
	home, tools := alone(t)
	if dir, err := downloads(); err != nil || dir != filepath.Join(home, "Downloads") {
		t.Error(dir, err)
	}
	if runtime.GOOS != "linux" {
		return
	}
	want := filepath.Join(home, "Pobrane")
	tool(t, tools, "xdg-user-dir", want)
	if dir, err := downloads(); err != nil || dir != want {
		t.Error(dir, err)
	}
	if _, err := os.Stat(want); err != nil {
		t.Error("the folder must be there", err)
	}
}

func TestOpener(t *testing.T) {
	const link = "https://x.example/"
	for system, want := range map[string][]string{"linux": {"xdg-open", link}, "darwin": {"open", link}, "windows": {"rundll32", "url.dll,FileProtocolHandler", link}} {
		if got := opener(system, link); !slices.Equal(got, want) {
			t.Error(system, got)
		}
	}
	alone(t)
	openBrowser(link) // without such a program, nothing happens
}

func TestServerStops(t *testing.T) {
	storage, err := store.Open(filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer storage.Close()
	srv, err := web.New(app.New(storage, demoSecrets{}, true), 0, "key", false, nil)
	if err != nil {
		t.Fatal(err)
	}
	srv.Close()
	if err := serveUntilStop(t.Context(), srv); err == nil {
		t.Error("the program must end with the error")
	}
}
