// Package compose writes, sends and keeps mail of the user.
package compose

import (
	"github.com/403-html/sheaf/internal/core"
)

// Composer has the mails that wait for their sending.
type Composer struct {
	*core.Core
	out outbox
}
