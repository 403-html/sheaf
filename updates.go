//go:build desktop

package main

import (
	"cmp"
	"context"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"

	"github.com/403-html/sheaf/internal/update"
	"github.com/403-html/sheaf/internal/web"
)

// Only tools/try-update sets these: a test has its own release page and key.
var updateHome, updatePubKey string

// keepNew looks for new versions. A program without a version, and the demo, never do.
func keepNew(app *application.App, desk *web.Desk, demo bool, auto func() bool) {
	if demo && updateHome == "" || !update.Newer(version, "0.0.0") {
		return
	}
	program, err := os.Executable()
	if err != nil {
		return
	}
	if real, err := filepath.EvalSymlinks(program); err == nil {
		program = real
	}
	home, pubKey := cmp.Or(updateHome, update.Home), cmp.Or(updatePubKey, update.PubKey)
	if pubKey == "" {
		return
	}
	if app.Updater.Init(updater.Config{CurrentVersion: version, Window: updater.WindowNone,
		Providers: []updater.Provider{update.Source{Home: home, PubKey: pubKey}}}) != nil {
		return
	}
	keeper := update.NewKeeper(app.Updater, version, update.ByHand(program), auto, desk.Tell)
	desk.Update = keeper
	desk.UpdatePage = home + "/latest"
	fixProgramList(version)
	go afterUpdate(program)
	go keeper.Run(context.Background())
}
