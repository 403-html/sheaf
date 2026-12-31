//go:build desktop

package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
)

// afterUpdate removes the old program. Windows holds that file until the program that swapped it has ended.
func afterUpdate(program string) {
	for range 10 {
		left := false
		files, _ := os.ReadDir(filepath.Dir(program))
		for _, f := range files {
			if strings.HasPrefix(f.Name(), filepath.Base(program)+".old.") {
				left = os.Remove(filepath.Join(filepath.Dir(program), f.Name())) != nil || left
			}
		}
		if !left {
			return
		}
		time.Sleep(time.Second)
	}
}

// fixProgramList writes the version after an update. Only the installer makes this entry.
func fixProgramList(version string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall\Sheaf`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	if old, _, err := k.GetStringValue("DisplayVersion"); err == nil && old != version {
		_ = k.SetStringValue("DisplayVersion", version)
	}
}
