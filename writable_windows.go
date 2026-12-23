package main

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
	"panessh/locales"
)

// warnUnwritable reports whether this copy cannot save its data, after
// saying why. Windows starts a program from a folder marked as untrusted, as
// some sandboxing tools mark the Desktop, with rights too low to write the
// user's application data: nothing the user enters would be kept.
func warnUnwritable() bool {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return false
	}
	if err = os.MkdirAll(dir, 0o700); err == nil {
		var f *os.File
		if f, err = os.CreateTemp(dir, ".write-*"); err == nil {
			f.Close()
			os.Remove(f.Name())
		}
	}
	if err == nil || !os.IsPermission(err) {
		return false
	}
	text, _ := windows.UTF16PtrFromString(locales.DataUnwritable(filepath.Clean(dir)))
	title, _ := windows.UTF16PtrFromString("PaneSSH")
	windows.MessageBox(0, text, title, windows.MB_OK|windows.MB_ICONWARNING)
	return true
}
