package update

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// ErrDeclined is that the user did not let the installer in.
var ErrDeclined = errors.New("update: not allowed to install")

// Install replaces the running copy with r, which was downloaded. The new
// version runs from the next start. With reopen it starts once the app has
// quit, which is the caller's to do; self is that the app then has to start
// itself again, as nothing else will.
func (u *Updater) Install(r *Release, reopen bool) (self bool, err error) {
	if !r.CanInstall() {
		return false, errors.New("update: nothing to install")
	}
	path := u.path(r)
	switch u.kind {
	case Installer:
		return false, runInstaller(path, r.file, u.target, reopen)
	case Portable:
		exe, err := os.Executable()
		if err != nil {
			return false, err
		}
		return true, replaceFiles(path, r.file, u.target, filepath.Base(exe))
	case MacARM, MacIntel:
		return false, replaceBundle(path, r.file, u.target, reopen)
	case Android:
		if err := checkFile(path, r.file); err != nil {
			return false, err
		}
		return false, u.hand(path)
	}
	return false, errors.New("update: nothing updates this copy")
}

// installerArgs are what the Windows installer is run with: /REOPEN is
// PaneSSH's own (packaging/windows/installer.nsh), and /D, the folder,
// comes last and unquoted, as NSIS wants it.
func installerArgs(target string, reopen bool) string {
	args := "/S"
	if reopen {
		args += " /REOPEN"
	}
	return args + " /D=" + target
}

// replaceFiles puts what the archive at path has in dir, the folder the app
// runs from as exe. What it replaces is renamed aside first, which Windows
// allows for a running executable, and goes back if anything fails; what
// cannot be deleted yet, MyGo deletes as the app next starts (.*.old-*).
// Everything else in the folder stays, as the data of a portable copy.
func replaceFiles(path string, want File, dir, exe string) (err error) {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := want.check(f); err != nil {
		return err
	}
	zr, err := zip.NewReader(f, want.Size)
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp(dir, ".PaneSSH.update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if err := unpack(zr, work); err != nil {
		return err
	}
	es, err := os.ReadDir(work)
	if err != nil {
		return err
	}
	var undo []func()
	defer func() {
		if err != nil {
			for i := len(undo) - 1; i >= 0; i-- {
				undo[i]()
			}
		}
	}()
	var olds []string
	hasExe := false
	for _, e := range es {
		name := e.Name()
		if strings.EqualFold(name, "PaneSSH.exe") {
			name, hasExe = exe, true // whatever the user calls it
		}
		src, dst := filepath.Join(work, e.Name()), filepath.Join(dir, name)
		if _, serr := os.Lstat(dst); serr == nil {
			old := filepath.Join(dir, "."+name+".old-"+strconv.Itoa(os.Getpid()))
			if err := os.Rename(dst, old); err != nil {
				return err
			}
			undo = append(undo, func() { _ = os.Rename(old, dst) })
			olds = append(olds, old)
		}
		if err := os.Rename(src, dst); err != nil {
			return err
		}
		undo = append(undo, func() { _ = os.Rename(dst, src) })
	}
	if !hasExe {
		return errors.New("update: the archive has no app")
	}
	for _, old := range olds {
		_ = os.RemoveAll(old)
	}
	return nil
}

// unpack writes the files of zr, which are all in one folder, to dir,
// without that folder.
func unpack(zr *zip.Reader, dir string) error {
	for _, f := range zr.File {
		_, name, _ := strings.Cut(f.Name, "/")
		if name == "" {
			continue
		}
		local := filepath.FromSlash(name)
		if !filepath.IsLocal(local) || !f.Mode().IsRegular() && !f.Mode().IsDir() {
			return fmt.Errorf("update: %q in the archive", f.Name)
		}
		dst := filepath.Join(dir, local)
		if f.Mode().IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := unpackFile(f, dst); err != nil {
			return err
		}
	}
	return nil
}

func unpackFile(f *zip.File, dst string) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, f.Mode().Perm()|0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, r)
	return errors.Join(err, w.Close())
}

// replaceBundle copies the app out of the disk image at path and leaves it
// to a shell to swap it with the bundle target once the app has quit: a
// bundle moved from under the running app would take its Dock tile along.
func replaceBundle(path string, want File, target string, reopen bool) (err error) {
	if err := checkFile(path, want); err != nil {
		return err
	}
	work, err := os.MkdirTemp(filepath.Dir(target), ".PaneSSH.update-")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(work)
		}
	}()
	mnt, app := filepath.Join(work, "image"), filepath.Join(work, "PaneSSH.app")
	if err := os.Mkdir(mnt, 0o700); err != nil {
		return err
	}
	if err := run("/usr/bin/hdiutil", "attach", "-quiet", "-nobrowse", "-readonly", "-noautoopen", "-mountpoint", mnt, path); err != nil {
		return err
	}
	err = run("/usr/bin/ditto", filepath.Join(mnt, "PaneSSH.app"), app)
	if derr := run("/usr/bin/hdiutil", "detach", "-quiet", "-force", mnt); derr != nil {
		err = errors.Join(err, derr)
	}
	if err != nil {
		return err
	}
	if err := run("/usr/bin/codesign", "--verify", "--deep", app); err != nil {
		return err
	}
	open := ""
	if reopen {
		open = "/usr/bin/open"
	}
	return exec.Command("/bin/sh", "-c", swapAfterExit, "panessh-update", strconv.Itoa(os.Getpid()), target, app, work, open).Start()
}

func run(name string, args ...string) error {
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", filepath.Base(name), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// swapAfterExit waits for the process $1 to exit, then puts the bundle $3
// where $2 is, the old one back if it cannot, removes the folder $4 it was
// made in, and opens the app with the command $5 if there is one.
const swapAfterExit = `pid=$1 target=$2 new=$3 work=$4 open=$5
trap '' HUP
while kill -0 "$pid" 2>/dev/null; do sleep 0.1; done
if mv "$target" "$work/old"; then
	mv "$new" "$target" || mv "$work/old" "$target"
fi
if [ -e "$target" ]; then rm -rf "$work"; fi
if [ -n "$open" ]; then exec "$open" "$target"; fi
`
