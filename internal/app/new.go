// Package app connects the features. The page and the program use only this one door.
package app

import (
	"sync"
	"sync/atomic"

	"github.com/403-html/sheaf/internal/compose"
	"github.com/403-html/sheaf/internal/core"
	"github.com/403-html/sheaf/internal/moves"
	"github.com/403-html/sheaf/internal/news"
	"github.com/403-html/sheaf/internal/rules"
	"github.com/403-html/sheaf/internal/search"
	"github.com/403-html/sheaf/internal/shelves"
	"github.com/403-html/sheaf/internal/sites"
	"github.com/403-html/sheaf/internal/store"
)

// App has all features, and the tasks that need more than one of them.
type App struct {
	*core.Core
	*moves.Moves
	*rules.Rules
	*compose.Composer
	*search.Finder
	*shelves.Shelver
	*sites.Guard
	*news.Watcher

	scanMu  sync.Mutex
	running *scanRun
	queued  atomic.Int64 // steps that the server has but did not do yet
}

func New(storage *store.Store, secrets core.Secrets, insecure bool) *App {
	shared := core.New(storage, secrets, insecure)
	return &App{
		Core:     shared,
		Moves:    &moves.Moves{Core: shared},
		Rules:    &rules.Rules{Core: shared},
		Composer: &compose.Composer{Core: shared},
		Finder:   &search.Finder{Core: shared},
		Shelver:  &shelves.Shelver{Core: shared},
		Guard:    &sites.Guard{Core: shared},
		Watcher:  &news.Watcher{Core: shared},
	}
}
