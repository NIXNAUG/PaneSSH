// Package apkinstall opens Android's installer. The Kotlin beside it runs in
// the app's host, and brings the permission to ask for an install, which
// only an app importing this package has.
package apkinstall

import (
	"context"
	"time"

	"github.com/egoist/mygo"
)

// Open shows the system's installer for the package at path, a file of the
// app's own. The user decides there, and the system replaces the app: what
// comes of it is not told.
func Open(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return mygo.Native("apkinstall").Call(ctx, "open", map[string]string{"path": path}, nil)
}
