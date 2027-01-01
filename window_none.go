//go:build !desktop

package main

import (
	"github.com/403-html/sheaf/internal/store"
	"github.com/403-html/sheaf/internal/web"
)

// This build has no window. It shows the page in the browser.
const hasWindow = false

// newWindow is never called in this build.
// uncovered: hasWindow is false
func newWindow(start, *store.Store, *web.Desk, string) func(string) error { return nil }
