// Package shelves makes the folders at the provider match the groups.
package shelves

import (
	"github.com/403-html/sheaf/internal/core"
)

// Shelver changes folders only after the user asks for it.
type Shelver struct {
	*core.Core
}
