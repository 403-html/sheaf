// Package sites warns about links to dangerous websites.
package sites

import (
	"github.com/403-html/sheaf/internal/core"
)

// Guard has the lists of dangerous websites.
type Guard struct {
	*core.Core
	sites sites
}
