package update

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

// The steps of an update. "" means that no newer version is known.
const (
	New     = "new"
	Loading = "loading"
	Ready   = "ready" // waits for a restart
)

// State tells the page about the update. ByHand means that Sheaf cannot replace its own file here.
type State struct {
	Now     string `json:"now"`
	Version string `json:"version"`
	Step    string `json:"step"`
	ByHand  bool   `json:"byHand"`
}

// Engine is the part of the Wails updater that Keeper needs.
type Engine interface {
	Check(context.Context) (*updater.Release, error)
	DownloadAndInstall(context.Context) error
	Restart(context.Context) error
}

// Keeper looks for a new version at the start and once a day. It downloads only if Auto says so, or after a click.
type Keeper struct {
	Engine Engine
	Auto   func() bool
	Tell   func() // the state changed
	mu     sync.Mutex
	state  State
}

const (
	first  = 15 * time.Second // the first scan of the mail goes first
	often  = 24 * time.Hour
	failed = time.Hour
)

func NewKeeper(engine Engine, now string, byHand bool, auto func() bool, tell func()) *Keeper {
	return &Keeper{Engine: engine, Auto: auto, Tell: tell, state: State{Now: now, ByHand: byHand}}
}

func (k *Keeper) State() State {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.state
}

// step goes on only from one of the given steps.
func (k *Keeper) step(to, version string, from ...string) bool {
	k.mu.Lock()
	for _, folder := range from {
		if k.state.Step == folder {
			k.state.Step = to
			if version != "" {
				k.state.Version = version
			}
			k.mu.Unlock()
			k.Tell()
			return true
		}
	}
	k.mu.Unlock()
	return false
}

// Run never ends. It looks at the clock each minute, because a sleeping computer stops timers.
func (k *Keeper) Run(ctx context.Context) {
	next := time.Now().Add(first).Round(0)
	for {
		if left := time.Until(next); left > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(min(left, time.Minute)):
			}
			continue
		}
		wait := often
		if k.Look(ctx) != nil {
			wait = failed
		}
		next = time.Now().Add(wait).Round(0)
	}
}

// Look asks for a new version, and gets it if the switch is on.
func (k *Keeper) Look(ctx context.Context) error {
	if text := k.State().Step; text == Loading || text == Ready {
		return nil
	}
	rel, err := k.Engine.Check(ctx)
	if err != nil || rel == nil {
		return err
	}
	if k.State().Version != rel.Version {
		k.step(New, rel.Version, "", New)
	}
	if k.Auto() && !k.State().ByHand {
		return k.Get(ctx)
	}
	return nil
}

// Get downloads the new version. A second call at the same time does nothing.
func (k *Keeper) Get(ctx context.Context) error {
	if k.State().ByHand || !k.step(Loading, "", New) {
		return nil
	}
	if err := k.Engine.DownloadAndInstall(ctx); err != nil {
		k.step(New, "", Loading)
		return err
	}
	k.step(Ready, "", Loading)
	return nil
}

// installed is what an update replaces. On macOS this is the whole folder of the app.
func installed(system, program string) string {
	if i := strings.Index(program, ".app/"); system == "darwin" && i > 0 {
		return program[:i+len(".app")]
	}
	return program
}

// ByHand reports whether this user cannot write a new program next to the old one, for example after a .deb.
func ByHand(program string) bool {
	file, err := os.CreateTemp(filepath.Dir(installed(runtime.GOOS, program)), ".sheaf-try-*")
	if err != nil {
		return true
	}
	file.Close()
	return os.Remove(file.Name()) != nil
}
