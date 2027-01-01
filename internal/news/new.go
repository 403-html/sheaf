// Package news tells the page about new mail.
package news

import (
	"sync"

	"github.com/403-html/sheaf/internal/core"
)

// Watcher waits for news at the mail servers, and knows the last visits.
type Watcher struct {
	*core.Core
	visitMu sync.Mutex // the last visits of the groups
	watch   watch
}
