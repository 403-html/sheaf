// Package search finds and lists mail.
package search

import (
	"github.com/403-html/sheaf/internal/core"
)

// Finder reads lists, folders and conversations.
type Finder struct {
	*core.Core
}
