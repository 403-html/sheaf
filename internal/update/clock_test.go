package update

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

// The first question comes soon after the start, then one each day. After an error it comes sooner.
func TestKeeperClock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(context.Background())
		engine := &fake{}
		keeper := NewKeeper(engine, "0.1.0", false, func() bool { return false }, func() {})
		done := make(chan bool)
		go func() { keeper.Run(ctx); done <- true }()
		for _, part := range []struct {
			wait time.Duration
			asks int
			bad  error
		}{{first - time.Second, 0, nil}, {2 * time.Second, 1, nil}, {often - time.Minute, 1, errors.New("offline")}, {2 * time.Minute, 2, errors.New("offline")}, {failed, 3, nil}, {failed, 3, nil}, {often, 4, nil}} {
			engine.bad = part.bad
			time.Sleep(part.wait)
			if synctest.Wait(); engine.ask != part.asks {
				t.Errorf("after %v: %d questions, want %d", part.wait, engine.ask, part.asks)
			}
		}
		stop()
		<-done
	})
}

func TestInstalled(t *testing.T) {
	const program = "/Applications/Sheaf.app/Contents/MacOS/sheaf"
	for system, want := range map[string]string{"darwin": "/Applications/Sheaf.app", "linux": program} {
		if got := installed(system, program); got != want {
			t.Errorf("%s: %s", system, got)
		}
	}
	for _, other := range []string{"/tmp/sheaf", ".app/sheaf"} {
		if got := installed("darwin", other); got != other {
			t.Error("this is in no app:", got)
		}
	}
}

func TestSourceWithoutSum(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	sum := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/latest/download/"+ListName {
			http.NotFound(w, r)
			return
		}
		text, _ := Sign(List{"0.2.0", map[string]File{"linux/amd64": {"sheaf.tar.gz", 1, sum}}}, key)
		_, _ = w.Write(text)
	}))
	defer server.Close()
	src := Source{server.URL, base64.StdEncoding.EncodeToString(pub)}
	if src.Name() != "sheaf" {
		t.Error(src.Name())
	}
	request := updater.CheckRequest{CurrentVersion: "0.1.0", Platform: "linux", Arch: "amd64"}
	for _, sum = range []string{"", "zz", "00ff"} {
		if rel, err := src.Check(context.Background(), request); err == nil {
			t.Errorf("%q: %v", sum, rel)
		}
	}
	src.Home += "/gone"
	if _, err := src.Check(context.Background(), request); err == nil || err.Error() != "status 404" {
		t.Error(err)
	}
}
