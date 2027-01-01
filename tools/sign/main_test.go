package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/403-html/sheaf/internal/update"
)

// The test makes its own key. The key for real releases is never here.
func TestSign(t *testing.T) {
	t.Setenv("SOME", "")
	out := strings.Builder{}
	if err := run([]string{"key"}, &out); err != nil {
		t.Fatal(err)
	}
	seed, err := base64.StdEncoding.DecodeString(out.String())
	if err != nil || len(seed) != ed25519.SeedSize {
		t.Fatal("no key", len(seed), err)
	}
	pub := base64.StdEncoding.EncodeToString(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey))
	dir := t.TempDir()
	sign := func() error { return run([]string{"0.2.0", dir}, io.Discard) }
	t.Setenv("UPDATE_KEY", "nothing")
	if err := sign(); err == nil || err.Error() != "UPDATE_KEY has no private key" {
		t.Error(err)
	}
	t.Setenv("UPDATE_KEY", out.String()+"\n")
	t.Setenv("PUBLIC", pub)
	if err := os.WriteFile(filepath.Join(dir, "sheaf-0.2.0-linux-amd64.tar.gz"), []byte("program"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := sign(); err == nil {
		t.Error("a release needs the file of each system")
	}
	t.Setenv("SOME", "1")
	if err := sign(); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join(dir, update.ListName))
	if err != nil {
		t.Fatal(err)
	}
	list, err := update.Read(text, pub)
	if err != nil || list.Version != "0.2.0" || len(list.Files) != 1 || list.Files["linux/amd64"].Size != 7 {
		t.Error(list, err)
	}
	if err := os.Remove(filepath.Join(dir, update.ListName)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PUBLIC", "") // then the key for real releases must fit, and this one does not
	if err := sign(); err == nil {
		t.Error("a wrong key must stop the release")
	}
	if _, err := os.Stat(filepath.Join(dir, update.ListName)); err == nil {
		t.Error("the wrong list is there")
	}
	if err := run(nil, io.Discard); err == nil {
		t.Error("no version")
	}
}
