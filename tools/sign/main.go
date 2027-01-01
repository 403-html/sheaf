// Command sign makes update.txt, the signed list of the files of a release.
//
//	go run ./tools/sign key           a new private key; the public key goes to the error output
//	go run ./tools/sign 0.2.0 dist    signs dist/ with the private key in UPDATE_KEY
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/403-html/sheaf/internal/update"
)

// uncovered: a test cannot end its own process
func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "sign:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	text := base64.StdEncoding
	if len(args) == 1 && args[0] == "key" {
		pub, key, err := ed25519.GenerateKey(nil)
		if err != nil {
			return err
		}
		fmt.Fprint(out, text.EncodeToString(key.Seed()))
		fmt.Fprintln(os.Stderr, "Public key:", text.EncodeToString(pub))
		return nil
	}
	if len(args) != 2 {
		return errors.New("sign key, or sign <version> <folder>")
	}
	seed, err := text.DecodeString(strings.TrimSpace(os.Getenv("UPDATE_KEY")))
	if err != nil || len(seed) != ed25519.SeedSize {
		return errors.New("UPDATE_KEY has no private key")
	}
	key := ed25519.NewKeyFromSeed(seed)
	version, dir := args[0], args[1]
	list := update.List{Version: version, Files: map[string]update.File{}}
	for system, end := range map[string]string{
		"linux/amd64": "linux-amd64.tar.gz", "linux/arm64": "linux-arm64.tar.gz",
		"windows/amd64": "windows-amd64.zip", "windows/arm64": "windows-arm64.zip",
		"darwin/amd64": "mac.zip", "darwin/arm64": "mac.zip",
	} {
		name := "sheaf-" + version + "-" + end
		data, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) && os.Getenv("SOME") != "" { // a test has the file of one system
			continue
		}
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		list.Files[system] = update.File{Name: name, Size: int64(len(data)), Sum: hex.EncodeToString(sum[:])}
	}
	signed, err := update.Sign(list, key)
	if err != nil {
		return err
	}
	// A wrong private key must stop the release, because no installed program would take it.
	if want := os.Getenv("PUBLIC"); want == "" {
		_, err = update.Read(signed, update.PubKey)
	} else {
		_, err = update.Read(signed, want)
	}
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, update.ListName), signed, 0o644)
}
