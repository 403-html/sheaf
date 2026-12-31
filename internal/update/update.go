// Package update finds a newer Sheaf on the release page. It installs only files from a list with the right signature.
package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

// Home is the release page. PubKey is public. It belongs to the private key that signs each release.
const (
	Home     = "https://github.com/403-html/sheaf/releases"
	PubKey   = "V1wKKu8UwVOqLFcNryl/XK8nSJjLjYaHcfnSVYYwpMs="
	ListName = "update.txt"
)

// File is one download. Sum is its SHA-256.
type File struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Sum  string `json:"sum"`
}

// List names the files of one version, by system and processor, such as "linux/amd64".
// The version is inside the signature, so nobody can offer an old program as a new one.
type List struct {
	Version string          `json:"version"`
	Files   map[string]File `json:"files"`
}

// Sign makes the text of the list: the signature in the first line, then the list.
func Sign(l List, key ed25519.PrivateKey) ([]byte, error) {
	b, err := json.MarshalIndent(l, "", " ")
	if err != nil {
		return nil, err
	}
	return append([]byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key, b))+"\n"), b...), nil
}

// Read checks the signature before it looks at the list.
func Read(text []byte, pubKey string) (List, error) {
	l := List{}
	pub, err := base64.StdEncoding.DecodeString(pubKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return l, errors.New("this program has no key for updates")
	}
	line, body, _ := bytes.Cut(text, []byte("\n"))
	sign, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(line)))
	if err != nil || !ed25519.Verify(pub, body, sign) {
		return l, errors.New("the signature of the update is wrong")
	}
	return l, json.Unmarshal(body, &l)
}

// Newer compares versions such as 0.2.0. A version of another form is never newer.
func Newer(a, b string) bool {
	x, ok := parts(a)
	y, ok2 := parts(b)
	if !ok || !ok2 {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func parts(v string) (n [3]int, ok bool) {
	p := strings.Split(v, ".")
	if len(p) != 3 {
		return n, false
	}
	for i, s := range p {
		v, err := strconv.ParseUint(s, 10, 31)
		if err != nil {
			return n, false
		}
		n[i] = int(v)
	}
	return n, true
}

// Source gives the releases to the updater of Wails, which swaps the program.
type Source struct{ Home, PubKey string }

func (Source) Name() string { return "sheaf" }

// ask sends no version and no other data about this computer.
func (s Source) ask(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Sheaf")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, fmt.Errorf("status %d", res.StatusCode)
	}
	return res.Body, nil
}

func (s Source) Check(ctx context.Context, q updater.CheckRequest) (*updater.Release, error) {
	ctx, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	r, err := s.ask(ctx, s.Home+"/latest/download/"+ListName)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	text, err := io.ReadAll(io.LimitReader(r, 1<<20))
	if err != nil {
		return nil, err
	}
	l, err := Read(text, s.PubKey)
	if err != nil {
		return nil, err
	}
	f, ok := l.Files[q.Platform+"/"+q.Arch]
	if !ok || !Newer(l.Version, q.CurrentVersion) {
		return nil, nil
	}
	sum, err := hex.DecodeString(f.Sum)
	if err != nil || len(sum) != 32 {
		return nil, errors.New("the list of the update has no checksum")
	}
	return &updater.Release{Version: l.Version, Artifact: updater.Artifact{Filename: f.Name, Size: f.Size},
		Verification: &updater.Verification{DigestAlgo: "sha256", Digest: sum}}, nil
}

func (s Source) Download(ctx context.Context, rel *updater.Release, to io.Writer, onProgress func(written, total int64)) error {
	ctx, stop := context.WithTimeout(ctx, 30*time.Minute)
	defer stop()
	r, err := s.ask(ctx, s.Home+"/download/v"+rel.Version+"/"+rel.Artifact.Filename)
	if err != nil {
		return err
	}
	defer r.Close()
	n, err := io.Copy(to, io.LimitReader(r, rel.Artifact.Size+1))
	onProgress(n, rel.Artifact.Size)
	return err
}
