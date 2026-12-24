//go:build !windows

package update

import "errors"

func runInstaller(string, File, string, bool) error {
	return errors.New("update: the installer is for Windows")
}
