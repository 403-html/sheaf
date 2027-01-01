package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

func TestNewer(t *testing.T) {
	for _, test := range []struct {
		a, b string
		want bool
	}{{"0.2.0", "0.1.0", true}, {"0.10.0", "0.9.9", true}, {"1.0.0", "0.9.9", true}, {"0.1.0", "0.1.0", false}, {"0.1.0", "0.2.0", false}, {"0.2.0", "dev", false}, {"", "0.1.0", false}, {"0.2.0-x", "0.1.0", false}} {
		if Newer(test.a, test.b) != test.want {
			t.Errorf("%s newer than %s", test.a, test.b)
		}
	}
}

func TestSource(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	_, other, _ := ed25519.GenerateKey(nil)
	mine, data := base64.StdEncoding.EncodeToString(pub), []byte("program")
	sum := sha256.Sum256(data)
	list := func(version string, private ed25519.PrivateKey) []byte {
		oneData, _ := Sign(List{version, map[string]File{"linux/amd64": {"sheaf.tar.gz", int64(len(data)), hex.EncodeToString(sum[:])}}}, private)
		return oneData
	}
	text := list("0.2.0", key)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest/download/update.txt":
			w.Write(text)
		case "/download/v0.2.0/sheaf.tar.gz":
			w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	src, request := Source{server.URL, mine}, updater.CheckRequest{CurrentVersion: "0.1.0", Platform: "linux", Arch: "amd64"}
	rel, err := src.Check(context.Background(), request)
	if err != nil || rel == nil || rel.Version != "0.2.0" || !bytes.Equal(rel.Verification.Digest, sum[:]) {
		t.Fatal(rel, err)
	}
	out := bytes.Buffer{}
	if err := src.Download(context.Background(), rel, &out, func(int64, int64) {}); err != nil || out.String() != "program" {
		t.Fatal(out.String(), err)
	}
	request.CurrentVersion = "0.2.0"
	if rel, err := src.Check(context.Background(), request); rel != nil || err != nil {
		t.Error("the same version is not an update")
	}
	request.CurrentVersion, request.Arch = "0.1.0", "riscv64"
	if rel, err := src.Check(context.Background(), request); rel != nil || err != nil {
		t.Error("no file for this processor")
	}
	request.Arch = "amd64"
	good := text
	for name, bad := range map[string][]byte{"another key": list("0.3.0", other), "changed text": bytes.Replace(good, []byte("0.2.0"), []byte("0.9.0"), 1), "no signature": []byte("{}"), "empty": nil} {
		text = bad
		if rel, err := src.Check(context.Background(), request); err == nil {
			t.Error(name, "must fail", rel)
		}
	}
	if _, err := Read(good, ""); err == nil {
		t.Error("no key must fail")
	}
}

func TestPubKey(t *testing.T) {
	if pub, err := base64.StdEncoding.DecodeString(PubKey); err != nil || len(pub) != ed25519.PublicKeySize {
		t.Fatal("the key for real releases is not valid")
	}
}

type fake struct {
	version  string
	bad      error
	got, ask int
}

func (f *fake) Check(context.Context) (*updater.Release, error) {
	f.ask++
	if f.version == "" {
		return nil, f.bad
	}
	return &updater.Release{Version: f.version}, nil
}
func (f *fake) DownloadAndInstall(context.Context) error { f.got++; return f.bad }
func (f *fake) Restart(context.Context) error            { return nil }

func TestKeeper(t *testing.T) {
	ctx, auto, told := context.Background(), false, []string{}
	engine := &fake{}
	var keeper *Keeper
	keeper = NewKeeper(engine, "0.1.0", false, func() bool { return auto }, func() { told = append(told, keeper.State().Step) })
	want := func(step string, got int) {
		t.Helper()
		if keeper.State().Step != step || engine.got != got {
			t.Fatal(keeper.State(), engine.got)
		}
	}
	keeper.Look(ctx)
	want("", 0)
	engine.version = "0.2.0"
	keeper.Look(ctx)
	keeper.Look(ctx)
	want(New, 0)
	if len(told) != 1 {
		t.Error("the same version tells once", told)
	}
	engine.bad = errors.New("offline")
	if keeper.Get(ctx) == nil {
		t.Error("must say that it failed")
	}
	want(New, 1)
	engine.bad, auto = nil, true
	keeper.Look(ctx)
	want(Ready, 2)
	asked := engine.ask
	keeper.Look(ctx)
	keeper.Get(ctx)
	want(Ready, 2)
	if engine.ask != asked {
		t.Error("a ready version needs no new question")
	}
	hand := NewKeeper(engine, "0.1.0", true, func() bool { return true }, func() {})
	hand.Look(ctx)
	hand.Get(ctx)
	if hand.State().Step != New || engine.got != 2 {
		t.Error("never downloads by itself", hand.State(), engine.got)
	}
}

func TestByHand(t *testing.T) {
	dir := t.TempDir()
	if ByHand(filepath.Join(dir, "sheaf")) {
		t.Error("this folder is open")
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Error("the try stays", left)
	}
	if !ByHand(filepath.Join(dir, "none", strings.Repeat("x", 3))) {
		t.Error("this folder is missing")
	}
}
