// Package compose writes, sends and keeps mail of the user.
package compose

import (
	"time"

	"github.com/403-html/sheaf/internal/core"
)

// Composer has the mails that wait for their sending.
type Composer struct {
	*core.Core
	Wait     time.Duration // the user can stop a mail for this long
	MaxFlush time.Duration // the end of the program waits this long for the mail servers
	out      outbox
}

func New(shared *core.Core) *Composer {
	wait := sendWait
	if shared.Insecure {
		wait = demoWait
	}
	return &Composer{Core: shared, Wait: wait, MaxFlush: flushTime}
}
