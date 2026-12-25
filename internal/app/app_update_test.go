package app

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/settings"
	"panessh/internal/platform/update"
	"panessh/locales"
)

// fakeUpdates offers a release and records what is done with it. A download
// waits for release.
type fakeUpdates struct {
	next    *update.Release
	err     error
	hold    chan struct{} // a download waits for it, when not nil
	downErr error
	instErr error
	self    bool

	checks, downloads int
	installed         []bool // reopen
}

func (f *fakeUpdates) Check(context.Context) (*update.Release, error) {
	f.checks++
	return f.next, f.err
}

func (f *fakeUpdates) Download(ctx context.Context, _ *update.Release, progress func(got, total int64)) error {
	f.downloads++
	progress(1, 2)
	if f.hold != nil {
		select {
		case <-f.hold:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return f.downErr
}

func (f *fakeUpdates) Install(_ *update.Release, reopen bool) (bool, error) {
	f.installed = append(f.installed, reopen)
	return f.self, f.instErr
}
func (f *fakeUpdates) AsksAdmin() bool { return true }
func (f *fakeUpdates) Clean()          {}

func updateApp(t *testing.T) (*App, *ui.Tester, *fakeUpdates, *int) {
	t.Helper()
	a, tt := newTestApp(t)
	f, quits := &fakeUpdates{next: update.TestRelease("2.5.0", "Faster.\n\n## 下载\n\nsetup.exe")}, 0
	a.p.Version, a.p.Updates, a.p.Quit = "2.4.0", f, func() { quits++ }
	return a, tt, f, &quits
}

func check(t *testing.T, a *App, tt *ui.Tester, asked bool) {
	t.Helper()
	a.checkUpdate(asked)
	waitFor(t, tt, "the check", func() bool { return !a.upChecking })
	tt.Frame()
}

// TestUpdateIsOffered: a newer version shows as a toast and in the top bar;
// the user chooses it in its sheet, and the quit it starts installs it.
func TestUpdateIsOffered(t *testing.T) {
	a, tt, f, quits := updateApp(t)
	m := locales.In("en")
	check(t, a, tt, false)
	mustFind(t, tt, m.UpdateAvailable("2.5.0"))
	if a.upSheet || f.downloads != 0 || a.UpdateOnQuit() != nil {
		t.Fatal("updated without being asked")
	}
	mustClick(t, tt, m.Updates())
	tt.Frame()
	mustFind(t, tt, "Faster.")
	if _, ok := tt.Find("setup.exe"); ok {
		t.Fatal("the sheet shows the downloads of the release's page")
	}
	f.hold = make(chan struct{})
	mustClick(t, tt, m.UpdateInstall())
	waitFor(t, tt, "the download", func() bool { return a.upDownloading && a.upGot.Load() == 1 })
	if *quits != 0 || a.UpdateOnQuit() != nil {
		t.Fatal("installed before it was downloaded")
	}
	close(f.hold)
	waitFor(t, tt, "the quit", func() bool { return *quits == 1 })
	install := a.UpdateOnQuit()
	if install == nil {
		t.Fatal("the quit does not install the update")
	}
	if quit, _ := a.UpdateOnQuit()(); quit {
		t.Fatal("a second quit did not wait for the install")
	}
	if quit, again := install(); !quit || again || len(f.installed) != 1 || !f.installed[0] {
		t.Fatalf("quit %v, again %v, installed %v", quit, again, f.installed)
	}
	waitFor(t, tt, "the install", func() bool { return !a.upInstalling })
	if a.UpdateOnQuit() != nil {
		t.Fatal("installs again as it quits")
	}
}

func TestUpdateReopensPortableCopy(t *testing.T) {
	a, tt, f, quits := updateApp(t)
	f.self = true
	check(t, a, tt, true)
	a.updateNow()
	waitFor(t, tt, "the quit", func() bool { return *quits == 1 })
	if quit, again := a.UpdateOnQuit()(); !quit || !again {
		t.Fatalf("quit %v, again %v", quit, again)
	}
}

// TestUpdateDeclined: when the user does not let the installer in, the app
// stays open and says so, and can be asked again.
func TestUpdateDeclined(t *testing.T) {
	a, tt, f, quits := updateApp(t)
	m := locales.In("en")
	f.instErr = update.ErrDeclined
	check(t, a, tt, true)
	a.updateNow()
	waitFor(t, tt, "the quit", func() bool { return *quits == 1 })
	if quit, _ := a.UpdateOnQuit()(); quit {
		t.Fatal("quit without the update the user wanted")
	}
	waitFor(t, tt, "the reason", func() bool { return a.upSheet })
	tt.Frame()
	mustFind(t, tt, m.UpdateErrDeclined())
	if a.UpdateOnQuit() != nil {
		t.Fatal("asks once more as the user quits")
	}
	f.instErr = nil
	mustClick(t, tt, m.UpdateInstall())
	waitFor(t, tt, "the second quit", func() bool { return *quits == 2 })
	if quit, _ := a.UpdateOnQuit()(); !quit || f.downloads != 1 {
		t.Fatal("the second try did not install")
	}
}

// TestUpdateAutomatic: set so, a newer version is downloaded and installed
// on quitting, and the app stays closed; a failure does not hold the quit.
func TestUpdateAutomatic(t *testing.T) {
	for _, instErr := range []error{nil, errors.New("disk full")} {
		a, tt, f, quits := updateApp(t)
		f.instErr = instErr
		a.settings.Updates = settings.UpdateAuto
		check(t, a, tt, false)
		waitFor(t, tt, "the download", func() bool { return a.upReady })
		tt.Frame()
		mustFind(t, tt, locales.In("en").UpdateReady("2.5.0"))
		if *quits != 0 {
			t.Fatal("quit by itself")
		}
		if quit, again := a.UpdateOnQuit()(); !quit || again || f.installed[0] {
			t.Fatalf("%v: quit %v, again %v, reopen %v", instErr, quit, again, f.installed)
		}
		waitFor(t, tt, "the install", func() bool { return !a.upInstalling })
		if a.UpdateOnQuit() != nil {
			t.Fatalf("%v: tries again in the same quit", instErr)
		}
	}
}

func TestUpdateSkippedAndCanceled(t *testing.T) {
	a, tt, f, quits := updateApp(t)
	m := locales.In("en")
	check(t, a, tt, true)
	f.hold = make(chan struct{})
	mustClick(t, tt, m.UpdateInstall())
	waitFor(t, tt, "the download", func() bool { return a.upDownloading })
	tt.Frame()
	mustClick(t, tt, m.Cancel())
	waitFor(t, tt, "the cancel", func() bool { return !a.upDownloading })
	if *quits != 0 || a.upReady || a.upErr != nil {
		t.Fatalf("quits %d, ready %v, %v", *quits, a.upReady, a.upErr)
	}
	tt.Frame()
	mustClick(t, tt, m.UpdateSkip())
	tt.Frame()
	if a.settings.SkipUpdate != "2.5.0" || a.updateOffered() != nil || a.upSheet {
		t.Fatal("not skipped")
	}
	a.settings.Updates = settings.UpdateAuto
	check(t, a, tt, false)
	if f.downloads != 1 {
		t.Fatal("downloaded a version the user skipped")
	}
	f.next = update.TestRelease("2.6.0", "")
	f.hold = nil
	check(t, a, tt, false)
	waitFor(t, tt, "the next version", func() bool { return a.upReady })
}

// TestUpdateOnAboutPage: the page says how the check went, and a request
// given up on does not take over a quit hours later.
func TestUpdateOnAboutPage(t *testing.T) {
	a, tt, f, quits := updateApp(t)
	m := locales.In("en")
	f.next, f.err = nil, http.ErrHandlerTimeout
	a.openSettings(prefAbout)
	tt.Frame()
	mustClick(t, tt, m.UpdateCheckNow())
	waitFor(t, tt, "the check", func() bool { return f.checks == 1 && !a.upChecking })
	tt.Frame()
	mustFind(t, tt, m.UpdateErrNetwork())
	f.err = nil
	mustClick(t, tt, m.UpdateCheckNow())
	waitFor(t, tt, "the check", func() bool { return f.checks == 2 && !a.upChecking })
	tt.Frame()
	mustFind(t, tt, m.UpdateLatest())
	f.next = update.TestRelease("2.5.0", "")
	mustClick(t, tt, m.UpdateCheckNow())
	waitFor(t, tt, "the sheet", func() bool { return a.upSheet })
	a.updateNow()
	waitFor(t, tt, "the quit", func() bool { return *quits == 1 })
	a.upQuit = time.Now().Add(-time.Hour)
	if a.UpdateOnQuit() != nil {
		t.Fatal("an old request installs the update")
	}
}

func TestReleaseNotes(t *testing.T) {
	for in, want := range map[string]string{
		"## 更新内容\n\n- a\n\n## 下载\n\n| x |\n\n### sub\n\ny\n\n## 说明\n\nb": "## 更新内容\n\n- a\n\n## 说明\n\nb",
		"# Download\nx\n# Fixes\ny":         "# Fixes\ny",
		"```sh\n## Downloads\n```\nz":       "```sh\n## Downloads\n```\nz",
		"#hash\n## Downloads faster\n- a\n": "#hash\n## Downloads faster\n- a",
		"":                                  "",
	} {
		if got := releaseNotes(in); got != want {
			t.Errorf("%q: got %q", in, got)
		}
	}
}

// TestUpdateOnPhone: the system installs over the app, which stays open and
// asks again when it did not; and a download the phone may have cleared is
// asked for again.
func TestUpdateOnPhone(t *testing.T) {
	f, quits := &fakeUpdates{next: update.TestRelease("2.5.0", "Faster.")}, 0
	a, tt := newPhoneApp(t, 360, 800, func(p *Platform) {
		p.Version, p.Updates, p.Quit = "2.4.0", f, func() { quits++ }
	})
	m := locales.In("en")
	a.openSettings(prefAbout)
	tt.Frame()
	mustClick(t, tt, m.UpdateCheckNow())
	waitFor(t, tt, "the check", func() bool { return a.upSheet })
	tt.Frame()
	mustFind(t, tt, m.PhoneUpdateAsks())
	if _, ok := tt.Find(m.UpdateAdmin()); ok {
		t.Error("speaks of Windows on a phone")
	}
	f.instErr = errors.New("no installer")
	mustClick(t, tt, m.PhoneUpdateInstall())
	waitFor(t, tt, "the failure", func() bool { return a.upErr != nil && !a.upInstalling })
	tt.Frame()
	mustFind(t, tt, m.UpdateErrInstall("no installer"))
	f.instErr = nil
	mustClick(t, tt, m.PhoneUpdateInstall())
	waitFor(t, tt, "the installer", func() bool { return len(f.installed) == 2 && !a.upInstalling })
	if a.upErr != nil || a.upSheet || quits != 0 || f.downloads != 2 {
		t.Errorf("error %v, sheet %v, quits %d, downloads %d", a.upErr, a.upSheet, quits, f.downloads)
	}
}

// TestUpdateDownloadedOnPhone: set to do so, a phone downloads by itself, and
// installs only when the user says so.
func TestUpdateDownloadedOnPhone(t *testing.T) {
	f := &fakeUpdates{next: update.TestRelease("2.5.0", "")}
	a, tt := newPhoneApp(t, 360, 800, func(p *Platform) { p.Version, p.Updates = "2.4.0", f })
	a.settings.Updates = settings.UpdateAuto
	check(t, a, tt, false)
	waitFor(t, tt, "the download", func() bool { return a.upReady })
	tt.Frame()
	mustFind(t, tt, locales.In("en").PhoneUpdateReady("2.5.0"))
	if len(f.installed) != 0 {
		t.Error("installed without being asked")
	}
}

// TestUpdateSheetFitsPhone: the buttons of the sheet stay inside a narrow
// phone's in every language.
func TestUpdateSheetFitsPhone(t *testing.T) {
	const width = 350
	f := &fakeUpdates{next: update.TestRelease("26.4", "Faster.")}
	a, tt := newPhoneApp(t, width, 800, func(p *Platform) { p.Version, p.Updates = "26.3", f })
	for _, l := range settings.Languages {
		tt.SetLocale(l)
		a.settings.Language = l
		check(t, a, tt, true)
		tt.Frame()
		m := locales.In(l)
		for _, label := range []string{m.UpdateSkip(), m.UpdateLater(), m.PhoneUpdateInstall()} {
			if r := mustFind(t, tt, label); r.X < 40 || r.X+r.W > width-40 {
				t.Errorf("%s: %q from %v to %v", l, label, r.X, r.X+r.W)
			}
		}
		a.upSheet = false
		tt.Frame()
	}
}

// TestUpdateWhileAway: Android shows no installer for an app the user left
// while it downloaded: the sheet waits with its button.
func TestUpdateWhileAway(t *testing.T) {
	f := &fakeUpdates{next: update.TestRelease("2.5.0", ""), hold: make(chan struct{})}
	a, tt := newPhoneApp(t, 360, 800, func(p *Platform) { p.Version, p.Updates = "2.4.0", f })
	check(t, a, tt, true)
	m := locales.In("en")
	mustClick(t, tt, m.PhoneUpdateInstall())
	waitFor(t, tt, "the download", func() bool { return a.upDownloading })
	a.SetMinimized(true)
	close(f.hold)
	waitFor(t, tt, "the end of the download", func() bool { return a.upReady })
	a.SetMinimized(false)
	tt.Frame()
	if len(f.installed) != 0 || !a.upSheet {
		t.Fatalf("installed %v, sheet %v", f.installed, a.upSheet)
	}
	mustClick(t, tt, m.PhoneUpdateInstall())
	waitFor(t, tt, "the installer", func() bool { return len(f.installed) == 1 })
}
