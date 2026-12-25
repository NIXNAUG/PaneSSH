package app

import (
	"context"
	"errors"
	"log"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"panessh/internal/data/layout"
	"panessh/internal/data/settings"
	"panessh/internal/platform/update"
	"panessh/internal/ui/icons"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
	"panessh/locales"
)

// Newer versions of PaneSSH: looked for a while after the start and then
// once a day, and as the user asks on the about page. One found shows as a
// toast and a button in the top bar, which open a sheet with its notes; the
// user updates from it, puts it off or skips the version. Set to update by
// itself, the app downloads it and installs it as the user quits.
//
// A phone's system installs it over the app, once the user agrees there: the
// app does not quit for it, and set to do so only downloads it by itself.

// Updater finds, downloads and installs newer versions (update.Updater).
// Its methods block and run off the UI thread.
type Updater interface {
	Check(ctx context.Context) (*update.Release, error)
	Download(ctx context.Context, r *update.Release, progress func(got, total int64)) error
	// Install puts r in place of the running copy; self is that the app
	// has to start itself again if it is to reopen.
	Install(r *update.Release, reopen bool) (self bool, err error)
	// AsksAdmin is that the system asks the user to allow the installer.
	AsksAdmin() bool
	// Clean removes downloads no longer needed.
	Clean()
}

const (
	updateFirst = 15 * time.Second // after the start, out of its way
	updateEvery = 24 * time.Hour
	// updateAsked is how long "update and restart" holds for the quit it
	// starts: a quit that a dialog held up and the user gave up on is not
	// taken up by one hours later.
	updateAsked = 2 * time.Minute
)

// updateState is a newer version, from finding it to installing it. The UI
// thread's, but for got. App embeds it.
type updateState struct {
	upChecking, upDownloading, upInstalling bool

	upLast time.Time // when a check last succeeded
	upErr  error     // of the last check, download or install
	upNew  *update.Release
	// upReady is that upNew is downloaded, upTold the version a toast told of
	upReady bool
	upTold  string
	upGot   atomic.Int64
	upStop  context.CancelFunc
	// upNow is that the user wants upNew installed once it is downloaded,
	// upQuit when the app began to quit for that, upTried that this quit
	// tried to install it
	upNow   bool
	upQuit  time.Time
	upTried bool
	upSheet bool
}

// startUpdates looks for newer versions while the app runs.
func (a *App) startUpdates() {
	if a.p.Updates == nil {
		return
	}
	go func() {
		a.p.Updates.Clean()
		t := time.NewTimer(updateFirst)
		defer t.Stop()
		for {
			select {
			case <-a.life.Done():
				return
			case <-t.C:
			}
			a.post(func() {
				// The clock's time, which goes on while the computer sleeps.
				if a.settings.Updates != settings.UpdateOff && time.Now().Round(0).Sub(a.upLast) >= updateEvery {
					a.checkUpdate(false)
				}
			})
			t.Reset(time.Hour)
		}
	}()
}

// checkUpdate looks for a newer version; asked is that the user wants to
// know, whatever the outcome.
func (a *App) checkUpdate(asked bool) {
	if a.p.Updates == nil || a.upChecking || a.upDownloading || a.upInstalling {
		return
	}
	a.upChecking, a.upErr = true, nil
	go func() {
		r, err := a.p.Updates.Check(a.life)
		a.post(func() { a.updateChecked(r, err, asked) })
	}()
}

func (a *App) updateChecked(r *update.Release, err error, asked bool) {
	a.upChecking = false
	if err != nil {
		log.Printf("check for updates: %v", err)
		a.upErr = err
		return
	}
	a.upLast = time.Now().Round(0)
	if r == nil || a.upNew == nil || r.Version != a.upNew.Version {
		a.upReady = false
	}
	a.upNew = r
	switch {
	case r == nil:
	case asked:
		a.upSheet = true
	case r.Version == a.settings.SkipUpdate || a.upReady:
	case a.settings.Updates == settings.UpdateAuto && r.CanInstall():
		a.downloadUpdate()
	case a.upTold != r.Version:
		a.upTold = r.Version
		a.updateToast(func(m locales.Messages) string { return m.UpdateAvailable(r.Version) }, locales.Messages.UpdateView, func() { a.upSheet = true })
	}
}

// updateToast tells of the update, with a button that runs do.
func (a *App) updateToast(title, action func(locales.Messages) string, do func()) {
	a.toast(func(m locales.Messages) ui.Toast {
		return ui.Toast{ID: "update", Title: title(m), Timeout: 15 * time.Second, Action: action(m), OnAction: func() { a.post(do) }}
	})
}

// updateOffered is the newer version to show in the top bar and on the More
// page, nil for none or one the user skipped.
func (a *App) updateOffered() *update.Release {
	if a.upNew == nil || a.upNew.Version == a.settings.SkipUpdate {
		return nil
	}
	return a.upNew
}

// updateNow installs the newer version, downloading it first, and starts
// the app again.
func (a *App) updateNow() {
	a.upNow, a.upErr = true, nil
	switch {
	case a.upReady && !a.p.Phone: // a phone may have cleared what was downloaded
		a.quitToUpdate()
	case !a.upDownloading:
		a.downloadUpdate()
	}
}

func (a *App) downloadUpdate() {
	r := a.upNew
	ctx, cancel := context.WithCancel(a.life)
	a.upDownloading, a.upErr, a.upStop = true, nil, cancel
	a.upGot.Store(0)
	go func() {
		defer cancel()
		var shown time.Time
		err := a.p.Updates.Download(ctx, r, func(got, _ int64) {
			a.upGot.Store(got)
			if now := time.Now(); now.Sub(shown) >= 100*time.Millisecond {
				shown = now
				a.invalidate()
			}
		})
		a.post(func() { a.updateDownloaded(r, err) })
	}()
}

func (a *App) updateDownloaded(r *update.Release, err error) {
	a.upDownloading, a.upStop = false, nil
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			log.Printf("download the update: %v", err)
			a.upErr = err
		}
		a.upNow = false
		return
	}
	a.upReady = true
	switch {
	case a.upNow:
		a.quitToUpdate()
	case a.settings.Updates == settings.UpdateAuto && a.upTold != r.Version:
		a.upTold = r.Version
		if a.p.Phone {
			a.updateToast(func(m locales.Messages) string { return m.PhoneUpdateReady(r.Version) }, locales.Messages.PhoneUpdateInstall, a.updateNow)
			return
		}
		a.updateToast(func(m locales.Messages) string { return m.UpdateReady(r.Version) }, locales.Messages.UpdateInstall, a.updateNow)
	}
}

// cancelUpdate gives up the update the sheet shows being downloaded.
func (a *App) cancelUpdate() {
	a.upNow = false
	if a.upStop != nil {
		a.upStop()
	}
}

// phoneInstall gives the update downloaded to the phone's installer, which
// shows over the app.
func (a *App) phoneInstall() {
	r := a.upNew
	a.upInstalling = true
	go func() {
		_, err := a.p.Updates.Install(r, false)
		if err != nil {
			log.Printf("install the update: %v", err)
		}
		a.post(func() { a.upInstalling, a.upErr, a.upSheet = false, err, err != nil })
	}()
}

// quitToUpdate quits the app, which installs the update on the way
// (UpdateOnQuit).
func (a *App) quitToUpdate() {
	if a.p.Phone && a.minimizedNow() {
		a.upNow = false // no installer shows for an app in the background: the sheet waits
		return
	}
	a.upNow, a.upSheet = false, false
	if a.p.Phone {
		a.phoneInstall()
		return
	}
	if a.p.Quit == nil {
		return
	}
	a.upQuit, a.upTried = time.Now(), false
	a.p.Quit()
}

// UpdateOnQuit is asked by the desktop when the app is about to quit and
// every window agreed. It returns what installs the update downloaded, if
// the user asked for it now or has updates installed by themselves; nil
// when there is nothing to do and the app may quit. The function blocks, and
// runs off the UI thread. It returns whether the app is to quit now, and
// whether it is then to start again by itself.
func (a *App) UpdateOnQuit() func() (quit, again bool) {
	if a.upInstalling {
		return func() (bool, bool) { return false, false } // the first quit goes on
	}
	now := time.Since(a.upQuit) < updateAsked
	r := a.upNew
	if a.p.Updates == nil || r == nil || !a.upReady || a.upTried ||
		!now && (a.settings.Updates != settings.UpdateAuto || r.Version == a.settings.SkipUpdate) {
		return nil
	}
	a.upInstalling, a.upTried = true, true
	return func() (bool, bool) {
		self, err := a.p.Updates.Install(r, now)
		if err != nil {
			log.Printf("install the update: %v", err)
		}
		a.post(func() {
			a.upInstalling, a.upErr = false, err
			if err != nil && now {
				// Still open, as the user wanted it to be: it tells why.
				a.upQuit, a.upSheet = time.Time{}, true
			}
		})
		return err == nil || !now, err == nil && now && self
	}
}

// updateError says what went wrong with the update.
func updateError(m locales.Messages, err error, installing bool) string {
	switch {
	case errors.Is(err, update.ErrSignature):
		return m.UpdateErrSignature()
	case errors.Is(err, update.ErrDeclined):
		return m.UpdateErrDeclined()
	case installing:
		return m.UpdateErrInstall(err.Error())
	}
	return m.UpdateErrNetwork()
}

// updatePill is the newer version in the top bar, its icon alone when small.
func (a *App) updatePill(c *ui.Context, m locales.Messages, tok theme.Tokens, small bool) {
	r := a.updateOffered()
	if r == nil {
		return
	}
	label := m.Updates()
	if small {
		label = ""
	}
	if kit.LabelButtonAs(c, tok, "shell:update", icons.Update, label, m.UpdateAvailable(r.Version), true) {
		a.upSheet = true
	}
}

// updateSection is the updates' card on the about page.
func (a *App) updateSection(c *ui.Context, m locales.Messages, tok theme.Tokens) {
	if a.p.Updates == nil {
		return
	}
	s, changed := a.settings, false
	a.settingsSection(c, tok, m.Updates(), func(g *settingsGroup) {
		note := ""
		switch {
		case a.upChecking:
			note = m.UpdateChecking()
		case a.upDownloading:
			note = m.UpdateDownloading(a.updatePercent())
		case a.upErr != nil:
			note = updateError(m, a.upErr, a.upReady)
		case a.upNew != nil:
			note = m.UpdateAvailable(a.upNew.Version)
		case !a.upLast.IsZero():
			note = m.UpdateLatest()
		}
		g.row(m.UpdateCheck(), note, func() {
			if a.upNew != nil {
				if kit.Pill(c, m.UpdateView(), true, false, false) {
					a.upSheet = true
				}
			} else if kit.Pill(c, m.UpdateCheckNow(), false, false, a.upChecking) {
				a.checkUpdate(true)
			}
		})
		auto := m.UpdateAuto()
		if a.p.Phone {
			auto = m.PhoneUpdateAuto()
		}
		g.choice("updates", m.UpdateHow(), "", []string{"", settings.UpdateAuto, settings.UpdateOff},
			[]string{m.UpdateNotify(), auto, m.UpdateOff()}, &s.Updates, &changed)
	})
	if !changed {
		return
	}
	if err := a.ApplySettings(s); err != nil {
		a.shellError(err)
		return
	}
	if s.Updates == settings.UpdateAuto {
		if r := a.updateOffered(); r != nil && r.CanInstall() && !a.upReady && !a.upDownloading {
			a.downloadUpdate()
		} else if r == nil {
			a.checkUpdate(false)
		}
	}
}

func (a *App) updatePercent() string {
	total := int64(0)
	if a.upNew != nil {
		total = a.upNew.Size()
	}
	if total <= 0 {
		return "0"
	}
	return strconv.FormatInt(min(a.upGot.Load()*100/total, 100), 10)
}

// updateSheet shows the newer version, its notes and what to do about it.
func (a *App) updateSheet(c *ui.Context, m locales.Messages) {
	r := a.upNew
	if !a.upSheet || r == nil {
		a.upSheet = false
		return
	}
	tok := kit.Tokens(c)
	busy := a.upNow && a.upDownloading || a.upInstalling
	open := true
	install := m.UpdateInstall()
	if a.p.Phone {
		install = m.PhoneUpdateInstall()
	}
	kit.Sheet(kit.StickyModal(c, &open, func() {
		ui.Column(c).Gap(theme.Space(4)).Width(kit.SheetWidth(c, 520)).MaxWidth(520).MinHeight(0).Shrink(1).Children(func() {
			ui.Row(c).Gap(theme.Space(3)).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Image(c, a.logo).Size(48, 48).Shrink(0).Radius(12)
				ui.Column(c).Gap(theme.Space(0.5)).Grow(1).Shrink(1).MinWidth(0).Children(func() {
					kit.SheetTitle(c, m.UpdateAvailable(r.Version))
					from := m.UpdateFrom(a.p.Version)
					if r.CanInstall() {
						from = m.UpdateFromSize(a.p.Version, humanSize(r.Size()))
					}
					ui.Text(c, from).FontSize(theme.Footnote).TextColor(tok.TextMuted)
				})
			})
			if notes := releaseNotes(r.Notes); notes != "" {
				kit.SheetScroll(ui.Scroll(c.Key("notes")).MaxHeight(300).Shrink(1).MinHeight(0)).Children(func() {
					markdown.View(c, notes, nil).FillWidth()
				})
			}
			if a.upErr != nil {
				ui.Text(c, updateError(m, a.upErr, a.upReady)).FontSize(theme.Footnote).TextColor(tok.Danger)
			}
			switch {
			case a.upInstalling:
				ui.Text(c, m.UpdateInstalling()).FontSize(theme.Footnote).TextColor(tok.TextMuted)
			case busy:
				ui.Column(c).Gap(theme.Space(2)).FillWidth().Children(func() {
					ui.Progress(c, float64(a.upGot.Load())/float64(max(r.Size(), 1))).FillWidth()
					ui.Text(c, m.UpdateDownloading(a.updatePercent())).FontSize(theme.Footnote).TextColor(tok.TextMuted)
				})
			case r.CanInstall():
				note := ""
				if a.anyConnected() {
					note = m.UpdateCloses()
				}
				switch {
				case a.p.Phone:
					note = strings.TrimSpace(note + "\n" + m.PhoneUpdateAsks())
				case a.p.Updates.AsksAdmin():
					note = strings.TrimSpace(note + "\n" + m.UpdateAdmin())
				}
				if note != "" {
					ui.Text(c, note).FontSize(theme.Footnote).TextColor(tok.TextMuted)
				}
			}
			buttons := ui.Row(c).Gap(theme.Space(2)).AlignItems(ui.Center).Shrink(0).FillWidth()
			if a.p.Phone {
				buttons.Wrap().Justify(ui.End) // three do not fit in some languages
			}
			buttons.Children(func() {
				if !busy && kit.Pill(c, m.UpdateSkip(), false, false, false) {
					open = false
					a.skipUpdate(r.Version)
				}
				if !a.p.Phone {
					ui.Spacer(c)
				}
				switch {
				case a.upInstalling:
				case busy:
					if kit.Pill(c, m.Cancel(), false, false, false) {
						a.cancelUpdate()
					}
				default:
					if kit.Pill(c, m.UpdateLater(), false, false, false) {
						open = false
					}
					if !r.CanInstall() {
						if kit.Pill(c, m.UpdatePage(), true, false, false) {
							c.OpenURL(r.Page)
							open = false
						}
					} else if kit.Pill(c, install, true, false, false) {
						// The sheet goes with the quit, not with this click.
						a.post(a.updateNow)
					}
				}
			})
		})
	}), tok)
	if !open && !a.upInstalling {
		a.upSheet, a.upNow = false, false // a download goes on, and waits
	}
}

// skipUpdate has the app not speak of version again.
func (a *App) skipUpdate(version string) {
	s := a.settings
	s.SkipUpdate = version
	if err := a.ApplySettings(s); err != nil {
		a.shellError(err)
	}
}

// anyConnected reports whether a terminal or files are open.
func (a *App) anyConnected() bool {
	for _, cn := range a.conns {
		if cn.s != nil && (cn.kind == layout.Terminal || cn.kind == layout.Files) {
			return true
		}
	}
	return false
}

// releaseNotes are the notes of a release without its table of downloads,
// which is for its page.
func releaseNotes(md string) string {
	var out []string
	skip := 0 // the level of the heading whose section is left out
	fence := ""
	for _, line := range strings.Split(md, "\n") {
		if f := codeFence(line); f != "" {
			switch {
			case fence == "":
				fence = f
			case strings.HasPrefix(f, fence):
				fence = ""
			}
		} else if level, title := heading(line); fence == "" && level > 0 {
			if skip == 0 || level <= skip {
				skip = 0
				switch strings.ToLower(title) {
				case "下载", "下載", "download", "downloads", "ダウンロード", "다운로드":
					skip = level
				}
			}
		}
		if skip == 0 {
			out = append(out, line)
		}
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// heading is the level and the title of a Markdown heading, 0 for another
// line.
func heading(line string) (int, string) {
	title := strings.TrimLeft(line, "#")
	level := len(line) - len(title)
	if level == 0 || level > 6 || title != "" && title[0] != ' ' {
		return 0, ""
	}
	return level, strings.TrimSpace(title)
}
