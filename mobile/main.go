// PaneSSH for phones: the servers, their metrics, terminals and files of
// the desktop app in one window laid out for a finger. It runs on Android,
// and in a window the size of a phone on a computer, to work on it:
//
//	go run ./mobile
package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"panessh/internal/app"
	"panessh/internal/platform/update"
	"panessh/internal/secret/keychain"
	"panessh/internal/ui/theme"
	"panessh/mobile/apkinstall"
)

// postUI never runs fn inline: callers may still hold application locks.
func postUI(fn func()) { go mygo.RunOnMain(fn) }

func themeSource(m theme.Mode) mygo.ThemeSource {
	switch m {
	case theme.Light:
		return mygo.ThemeLight
	case theme.Dark:
		return mygo.ThemeDark
	}
	return mygo.ThemeSystem
}

// platform is the app's hooks into MyGo.
func platform() app.Platform {
	return app.Platform{
		Phone:          true,
		Post:           postUI,
		ResolveStorage: storagePaths,
		InstallStdLog:  true,
		Version:        mygo.App.Version(),
		CacheDir:       cacheDir(),
		Secrets:        keychain.System{},
		QuietKeychain:  true, // the system's key store asks nothing
		SetTheme:       func(m theme.Mode) { mygo.Theme.SetSource(themeSource(m)) },
		SetLocale:      mygo.App.SetLocale,
		OpenPath:       mygo.Shell.OpenPath,
		CopySecret: func(text string) error {
			return mygo.Clipboard.Write(transfer.TextData(text), mygo.ClipboardOptions{Concealed: true})
		},
		PickFile: func(title string, _ ...string) (string, error) {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: title})
			if err != nil || len(paths) == 0 {
				return "", err
			}
			return paths[0], nil
		},
		PickFiles: func(title string, _ ...string) ([]string, error) {
			return mygo.Dialog.Open(mygo.OpenDialogOptions{Title: title, Multiple: true})
		},
		SaveCopy: mygo.Dialog.SaveCopy,
		WatchNetwork: func(ctx context.Context, changed func()) {
			stop := mygo.Network.OnChanged(func(mygo.NetworkStatus) { changed() })
			<-ctx.Done()
			stop()
		},
		Awake:   &screen{},
		Updates: updates(),
		Quit:    mygo.App.Quit,
	}
}

// updates updates the app from the releases; nil where it is no package of
// Android's, as in a window on a computer.
func updates() app.Updater {
	dir, err := mygo.App.Path(mygo.PathCache)
	if err != nil || runtime.GOOS != "android" || mygo.IsDev() {
		return nil
	}
	if u := update.NewAndroid(mygo.App.Version(), filepath.Join(dir, "updates"), apkinstall.Open); u != nil {
		return u
	}
	return nil
}

// screen is the hold that keeps the screen on, and with it the app running:
// a phone stops what it does not show.
type screen struct{ release func() }

func (s *screen) Hold() error {
	s.release = mygo.Power.KeepAwake("PaneSSH", true)
	return nil
}

func (s *screen) Release() error {
	if s.release != nil {
		s.release()
		s.release = nil
	}
	return nil
}

func cacheDir() string {
	d, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return ""
	}
	return filepath.Join(d, "open")
}

func storagePaths() (app.StoragePaths, error) {
	dir := os.Getenv("PANESSH_DATA_DIR")
	if dir == "" {
		var err error
		if dir, err = mygo.App.Path(mygo.PathUserData); err != nil {
			return app.StoragePaths{}, err
		}
	}
	return app.StoragePaths{DataDir: dir, LogsDir: filepath.Join(dir, "logs"), LockPath: filepath.Join(dir, "secrets.lock"), Scope: "PaneSSH"}, nil
}

func main() {
	mygo.App.WhenReady(func() {
		a, _ := app.New(platform()) // what fails is told in the window
		mygo.App.OnQuit(a.Close)
		mygo.NewWindow(mygo.WindowOptions{
			Title:           "PaneSSH",
			Width:           412,
			Height:          892,
			BackgroundColor: "light-dark(#EDEDF0,#0E0E10)",
			Content:         ui.View(a.View),
		})
		a.Start()
		mygo.Power.OnSuspend(func() { a.SetMinimized(true) })
		mygo.Power.OnResume(func() {
			a.SetMinimized(false)
			// The connections may be gone since: tell now, rather than when
			// something is typed.
			a.NetworkChanged()
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
