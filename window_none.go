//go:build !desktop

package main

import (
	"github.com/403-html/sheaf/internal/store"
	"github.com/403-html/sheaf/internal/web"
)

// This build has no window. It shows the page in the browser.
const hasWindow = false

func newWindow(*store.Store, *web.Desk, string, bool, bool, string) func(string) error { return nil }
