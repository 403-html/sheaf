// Package search finds and lists mail.
package search

import (
	"time"

	"github.com/403-html/sheaf/internal/core"
)

// Finder reads lists, folders and conversations.
type Finder struct {
	*core.Core
	FolderTime time.Duration // the longest search in one folder
}

const folderTime = 25 * time.Second

func New(shared *core.Core) *Finder { return &Finder{Core: shared, FolderTime: folderTime} }
