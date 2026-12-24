package update

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"golang.org/x/sys/windows"
)

// runInstaller starts the installer at path, silently, as administrator,
// which Windows asks the user about; it returns once the installer runs.
// The installer waits for the app to quit before it replaces its files.
func runInstaller(path string, want File, target string, reopen bool) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	// Held until the installer runs, letting nobody write or replace the
	// file: what runs as administrator is what was checked.
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(h), path)
	defer f.Close()
	if err := want.check(f); err != nil {
		return err
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	args, err := windows.UTF16PtrFromString(installerArgs(target, reopen))
	if err != nil {
		return err
	}
	dir, _ := windows.UTF16PtrFromString(filepath.Dir(path))

	// The shell wants COM on the thread that calls it.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE) == nil {
		defer windows.CoUninitialize()
	}
	err = windows.ShellExecute(0, verb, name, args, dir, windows.SW_SHOWNORMAL)
	if errors.Is(err, windows.ERROR_CANCELLED) || errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return ErrDeclined
	}
	return err
}
