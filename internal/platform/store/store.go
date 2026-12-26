// Package store tells a copy of the app that the Microsoft Store installed.
// The Store updates it, its own folder is read-only, and Windows redirects
// what it creates in the user's application data to a folder other programs
// do not see: it keeps its data in the folder of its package instead.
package store

import (
	"os"
	"path/filepath"
)

// Dirs are the folders of the app's package.
type Dirs struct {
	Data  string // kept until the app is uninstalled
	Cache string // the system may clear it
}

// Find is where the running copy keeps its files; false when it is not from
// the Store.
func Find() (Dirs, bool) { return dirs(family(), os.Getenv("LOCALAPPDATA")) }

func dirs(family, local string) (Dirs, bool) {
	if family == "" || local == "" {
		return Dirs{}, false
	}
	root := filepath.Join(local, "Packages", family)
	return Dirs{Data: filepath.Join(root, "LocalState", "data"), Cache: filepath.Join(root, "LocalCache", "PaneSSH")}, true
}
