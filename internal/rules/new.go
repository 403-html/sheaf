// Package rules keeps the decisions of the user, and runs them on new mail.
package rules

import (
	"github.com/403-html/sheaf/internal/core"
)

// Rules changes the rules, the built-in groups and the sweeps.
type Rules struct {
	*core.Core
}
