package app

import (
	"errors"
	"reflect"

	"panessh/internal/data/settings"
	"panessh/internal/secret/keychain"
)

// Settings returns the settings in effect.
func (a *App) Settings() settings.Settings { return a.settings }

// ApplySettings applies and saves settings.
func (a *App) ApplySettings(s settings.Settings) error {
	if !a.ready() {
		return keychain.ErrLocked
	}
	s.Normalize()
	old := a.settings
	iconChanged := s.TrayIcon != old.TrayIcon && a.p.SetTrayIcon != nil
	if iconChanged {
		if err := a.p.SetTrayIcon(s.TrayIcon); err != nil {
			return err
		}
	}
	if a.p.DataDir != "" {
		if err := a.saveSettingsLayout(s, old); err != nil {
			if iconChanged {
				err = errors.Join(err, a.p.SetTrayIcon(old.TrayIcon))
			}
			return err
		}
	}
	a.settings = s
	a.syncMCPHosts(s)
	if idleSettingsChanged(old, s) {
		a.syncIdleSend()
	}
	a.xferZmodemOn.Store(s.ZmodemEnabled())
	a.xferTrzszOn.Store(s.TrzszEnabled())
	if old.Background != s.Background {
		a.background.preview = nil
		a.invalidate()
	}
	for _, c := range a.conns {
		if c.ai == nil {
			continue
		}
		oldACP, _ := old.ACP(c.ai.agent)
		newACP, _ := s.ACP(c.ai.agent)
		all := settings.IsACP(c.ai.agent) && !oldACP.SameLaunch(newACP) ||
			old.AIReviewProvider != s.AIReviewProvider || old.AIReviewKind != s.AIReviewKind ||
			old.AIReviewModel != s.AIReviewModel || old.AIReviewStrictness != s.AIReviewStrictness ||
			old.AIRedact != s.AIRedact || old.AIDefaultMode != s.AIDefaultMode
		if all || c.ai.agent == "builtin" && !reflect.DeepEqual(providerIn(old, c.ai.provider), providerIn(s, c.ai.provider)) || !reflect.DeepEqual(providerIn(old, old.AIReviewProvider), providerIn(s, s.AIReviewProvider)) {
			a.invalidateAI(c)
		} else if c.ai.agent == "builtin" && old.MaxToolCalls() != s.MaxToolCalls() {
			// The built-in agent reads the limit as a turn starts or
			// continues, so the turn running is left to finish; an
			// external agent counts its own calls.
			c.ai.dirty = true
		}
	}
	if s.Skin != old.Skin {
		a.useSkin()
	}
	if s.Theme != old.Theme && a.p.SetTheme != nil {
		a.p.SetTheme(s.Theme)
	}
	if s.Language != old.Language && a.p.SetLocale != nil {
		a.p.SetLocale(s.Language)
	}
	if !reflect.DeepEqual(s.Highlight, old.Highlight) {
		a.hl = nil
	}
	if s.TerminalFontSize != old.TerminalFontSize || s.TerminalLineHeight != old.TerminalLineHeight || s.TerminalCharWidth != old.TerminalCharWidth {
		for _, c := range a.conns {
			if c.tv != nil {
				c.tv.FontSize = float32(s.TerminalFontSize)
				a.spaceTerm(c.tv)
			}
		}
	}
	concurrencyChanged := s.TransferConcurrency != old.TransferConcurrency
	uploadModeChanged := s.UploadFileMode != old.UploadFileMode
	hiddenChanged := s.HideHiddenLocal != old.HideHiddenLocal || s.HideHiddenRemote != old.HideHiddenRemote
	if concurrencyChanged || uploadModeChanged || hiddenChanged {
		for _, c := range a.conns {
			if c.fs == nil {
				continue
			}
			if concurrencyChanged {
				c.fs.transfers.SetConcurrency(s.TransferConcurrency)
			}
			if uploadModeChanged {
				c.fs.transfers.SetUploadMode(s.UploadMode())
			}
			if hiddenChanged {
				c.fs.remote.setShowHidden(!s.HideHiddenRemote)
				c.fs.local.setShowHidden(!s.HideHiddenLocal)
			}
		}
	}
	if s.OSC52MaxBytes != old.OSC52MaxBytes {
		for _, c := range a.conns {
			if c.tv != nil && c.s != nil && c.s.Term != nil {
				c.s.Term.SetOSC52Max(s.OSC52MaxBytes)
			}
		}
	}
	if uiF, termF, fbF := s.UIFont != old.UIFont, s.TerminalFont != old.TerminalFont, s.TerminalFallbackFont != old.TerminalFallbackFont; uiF || termF || fbF {
		a.resolveFonts(uiF, termF, fbF)
	}
	if s.MCPEnabled != old.MCPEnabled || s.MCPPort != old.MCPPort {
		a.syncMCP()
	}
	if !s.CommandDoneNotify && old.CommandDoneNotify {
		a.clearCmdWatch()
	}
	a.syncChoices()
	return nil
}

func (a *App) syncChoices() {
	a.lkOn.Store(a.settings.LocalKeys)
	a.lkMCP.Store(a.settings.LocalKeys && a.settings.LocalKeysMCP)
	a.syncAgentSocket()
	a.xferZmodemOn.Store(a.settings.ZmodemEnabled())
	a.xferTrzszOn.Store(a.settings.TrzszEnabled())
	a.returnDirOn.Store(a.settings.ReturnToFolder)
	sh := a.shell(localID)
	a.preShell.Store(&sh)
	a.awake.SetEnabled(a.settings.KeepAwake)
	a.syncMCPHosts(a.settings)

	a.fontChoice = float64(a.settings.TerminalFontSize)
	a.lineChoice = float64(a.settings.TerminalLineHeight)
	a.widthChoice = float64(a.settings.TerminalCharWidth)

	a.idleChoice = float64(a.settings.AntiIdleSeconds)
	a.idleSendText = a.settings.AntiIdleSend
	a.idleSendCustom = !isIdlePreset(a.settings.AntiIdleSend)
	a.concChoice = float64(a.settings.TransferConcurrency)
	a.openMBChoice = float64(a.settings.OpenConfirmMB)
	a.osc52KiB = float64(a.settings.OSC52MaxBytes >> 10)

	a.filesSplit = a.settings.FilesSplit

	a.metMount = a.settings.MetricsMount
	a.upMode = a.settings.UploadFileMode
	a.rzArgs = a.settings.TerminalTransfer.RzArgs
	a.trzArgs = a.settings.TerminalTransfer.TrzArgs
	a.aiLines = float64(a.settings.AIContextLines)
	a.aiDays = float64(a.settings.AIAuditRetentionDays)
	a.aiWait = float64(a.settings.AIRequestTimeout)
	a.aiCalls = maxToolCallsText(a.settings.AIMaxToolCalls)
	a.mcpPort = float64(a.settings.MCPPort)
}

func (a *App) applyWindowSettings() {
	if a.p.SetTheme != nil {
		a.p.SetTheme(a.settings.Theme)
	}
	if a.p.SetLocale != nil && a.settings.Language != "" {
		a.p.SetLocale(a.settings.Language)
	}
}

// startIndependent starts work that does not access saved secrets.
func (a *App) startIndependent() {
	if a.unlock.started {
		return
	}
	a.unlock.started = true
	a.watchNetwork()

	a.loadLayout()
	if root, err := a.cacheDir(); err == nil {
		go cleanCache(root)
	}

	a.post(func() {
		a.launchReady = true
		if len(a.launchActions) == 0 && a.settings.OpenLocalOnStart && len(a.ws.Tabs) == 0 {
			a.OpenLocalTerminal()
		}
		a.openLaunches()
	})
}
