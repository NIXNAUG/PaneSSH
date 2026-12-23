package app

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"
	"panessh/internal/term/termview"
	"panessh/internal/term/vt"
)

func TestWindowsTerminalClipboardShortcuts(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows terminal shortcuts")
	}
	const selected = "remote output"
	const copied = "外部文本"
	for _, tc := range []struct {
		name          string
		mods          ui.Modifiers
		key           ui.Key
		selection     bool
		clipboard     string
		wantClipboard string
		wantInput     string
	}{
		{"paste text", ui.Ctrl, ui.KeyV, false, copied, copied, "\x1b[200~" + copied + "\x1b[201~"},
		{"paste empty clipboard", ui.Ctrl, ui.KeyV, false, "", "", ""},
		{"copy selection", ui.Ctrl, ui.KeyC, true, copied, selected, ""},
		{"interrupt without a selection", ui.Ctrl, ui.KeyC, false, copied, copied, "\x03"},
		{"shifted paste", ui.Ctrl | ui.Shift, ui.KeyV, false, copied, copied, "\x1b[200~" + copied + "\x1b[201~"},
		{"shifted copy without a selection", ui.Ctrl | ui.Shift, ui.KeyC, false, copied, copied, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sent []byte
			term := vt.New(20, 4)
			term.Write([]byte("\x1b[?2004h" + selected))
			tv := termview.New(recordTarget{term: term, out: &sent}, 13)
			tv.Keys = termKeys(nil)
			tv.Selected, tv.SelB = tc.selection, vt.Pos{Col: len(selected) - 1}
			cb := &keptClipboard{text: tc.clipboard}
			if !tv.Input(ui.InputEvent{Kind: ui.InputKeyDown, Key: tc.key, Mods: tc.mods}, cb) {
				t.Fatal("terminal did not handle the shortcut")
			}
			if cb.text != tc.wantClipboard || string(sent) != tc.wantInput {
				t.Errorf("clipboard %q, sent %q; want clipboard %q, sent %q", cb.text, sent, tc.wantClipboard, tc.wantInput)
			}
		})
	}
}

// TestTerminalClipboardShortcuts verifies configurable terminal copy/paste
// shortcuts across Linux, Windows and macOS, including smart Ctrl+C
// interrupt fallback, uncustomized Windows Ctrl+Shift compatibility,
// releasing replaced keys to the shell, and text swallowing.
func TestTerminalClipboardShortcuts(t *testing.T) {
	const selected = "remote output"
	const copied = "pasted text"
	const bracketed = "\x1b[200~" + copied + "\x1b[201~"

	for _, tc := range []struct {
		name          string
		goos          string
		shortcuts     map[string]string
		mods          ui.Modifiers
		key           ui.Key
		selection     bool
		followText    string
		wantClipboard string
		wantInput     string
		wantSwallow   bool
	}{
		// Linux defaults: Ctrl+Shift+C/V copy and paste; plain Ctrl+C/V reach the shell.
		{"linux default copy", "linux", nil, ui.Ctrl | ui.Shift, ui.KeyC, true, "", selected, "", true},
		{"linux default copy no selection", "linux", nil, ui.Ctrl | ui.Shift, ui.KeyC, false, "", copied, "", true},
		{"linux default paste", "linux", nil, ui.Ctrl | ui.Shift, ui.KeyV, false, "", copied, bracketed, true},
		{"linux default ctrl+c interrupts even with selection", "linux", nil, ui.Ctrl, ui.KeyC, true, "", copied, "\x03", true},
		{"linux default ctrl+v reaches shell", "linux", nil, ui.Ctrl, ui.KeyV, false, "", copied, "\x16", true},
		{"linux default shift+insert pastes", "linux", nil, ui.Shift, ui.KeyInsert, false, "a", copied, bracketed + "a", false},
		{"linux default ctrl+insert copies selection", "linux", nil, ui.Ctrl, ui.KeyInsert, true, "", selected, "", false},
		{"linux default ctrl+insert reaches program without selection", "linux", nil, ui.Ctrl, ui.KeyInsert, false, "", copied, "\x1b[2;5~", false},
		{"linux custom ctrl+insert paste wins over fallback copy", "linux", map[string]string{actTermPaste: "ctrl+insert"}, ui.Ctrl, ui.KeyInsert, true, "", copied, bracketed, false},

		// Linux customized to Ctrl+C / Ctrl+V: smart Ctrl+C copies selection or interrupts.
		{"linux custom ctrl+c copies selection", "linux", map[string]string{actTermCopy: "ctrl+c", actTermPaste: "ctrl+v"}, ui.Ctrl, ui.KeyC, true, "", selected, "", true},
		{"linux custom ctrl+c interrupts without selection", "linux", map[string]string{actTermCopy: "ctrl+c", actTermPaste: "ctrl+v"}, ui.Ctrl, ui.KeyC, false, "", copied, "\x03", true},
		{"linux custom ctrl+v pastes", "linux", map[string]string{actTermCopy: "ctrl+c", actTermPaste: "ctrl+v"}, ui.Ctrl, ui.KeyV, false, "", copied, bracketed, true},
		{"linux custom ctrl+c/v releases ctrl+shift+v", "linux", map[string]string{actTermCopy: "ctrl+c", actTermPaste: "ctrl+v"}, ui.Ctrl | ui.Shift, ui.KeyV, false, "", copied, "\x16", true},

		// Linux customized to Alt / Super / Insert combinations.
		{"linux custom alt+v pastes and swallows text", "linux", map[string]string{actTermPaste: "alt+v"}, ui.Alt, ui.KeyV, false, "v", copied, bracketed, true},
		{"linux custom super+v pastes", "linux", map[string]string{actTermPaste: "super+v"}, ui.Super, ui.KeyV, false, "v", copied, bracketed, true},
		{"linux custom ctrl+insert copies without swallow", "linux", map[string]string{actTermCopy: "ctrl+insert"}, ui.Ctrl, ui.KeyInsert, true, "x", selected, "x", false},
		{"linux custom shift+insert copy overrides fallback paste", "linux", map[string]string{actTermCopy: "shift+insert"}, ui.Shift, ui.KeyInsert, true, "x", selected, "x", false},

		// Windows defaults keep Ctrl+C/V and Ctrl+Shift+C/V; customizing releases old keys.
		{"windows default ctrl+v pastes", "windows", nil, ui.Ctrl, ui.KeyV, false, "", copied, bracketed, true},
		{"windows default ctrl+shift+v pastes", "windows", nil, ui.Ctrl | ui.Shift, ui.KeyV, false, "", copied, bracketed, true},
		{"windows default ctrl+c copies selection", "windows", nil, ui.Ctrl, ui.KeyC, true, "", selected, "", true},
		{"windows default ctrl+c interrupts without selection", "windows", nil, ui.Ctrl, ui.KeyC, false, "", copied, "\x03", true},
		{"windows default ctrl+shift+c no selection consumes key", "windows", nil, ui.Ctrl | ui.Shift, ui.KeyC, false, "", copied, "", true},
		{"windows default ctrl+insert copies selection", "windows", nil, ui.Ctrl, ui.KeyInsert, true, "", selected, "", false},
		{"windows custom copy keeps ctrl+insert", "windows", map[string]string{actTermCopy: "ctrl+shift+c"}, ui.Ctrl, ui.KeyInsert, true, "", selected, "", false},
		{"windows custom ctrl+shift+v releases ctrl+v to shell", "windows", map[string]string{actTermPaste: "ctrl+shift+v"}, ui.Ctrl, ui.KeyV, false, "", copied, "\x16", true},
		{"windows custom ctrl+shift+v pastes", "windows", map[string]string{actTermPaste: "ctrl+shift+v"}, ui.Ctrl | ui.Shift, ui.KeyV, false, "", copied, bracketed, true},
		{"windows custom ctrl+shift+c releases ctrl+c even with selection", "windows", map[string]string{actTermCopy: "ctrl+shift+c"}, ui.Ctrl, ui.KeyC, true, "", copied, "\x03", true},
		{"windows custom paste on ctrl+shift+c wins over copy fallback", "windows", map[string]string{actTermPaste: "ctrl+shift+c"}, ui.Ctrl | ui.Shift, ui.KeyC, true, "", copied, bracketed, true},

		// macOS custom shortcuts also work and swallow Option-typed characters.
		{"darwin custom alt+v pastes and swallows option char", "darwin", map[string]string{actTermPaste: "alt+v"}, ui.Alt, ui.KeyV, false, "√", copied, bracketed, true},
		{"darwin custom ctrl+shift+c copies", "darwin", map[string]string{actTermCopy: "ctrl+shift+c"}, ui.Ctrl | ui.Shift, ui.KeyC, true, "", selected, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sent []byte
			term := vt.New(20, 4)
			term.Write([]byte("\x1b[?2004h" + selected))
			tv := termview.New(recordTarget{term: term, out: &sent}, 13)
			tv.Keys = termKeys(tc.shortcuts)
			tv.Selected, tv.SelB = tc.selection, vt.Pos{Col: len(selected) - 1}
			cb := &keptClipboard{text: copied}
			if !tv.InputFor(tc.goos, ui.InputEvent{Kind: ui.InputKeyDown, Key: tc.key, Mods: tc.mods}, cb) {
				t.Fatal("terminal did not handle key")
			}
			if tv.Swallow != tc.wantSwallow {
				t.Errorf("swallow = %v, want %v", tv.Swallow, tc.wantSwallow)
			}
			if tc.followText != "" {
				tv.InputFor(tc.goos, ui.InputEvent{Kind: ui.InputText, Text: tc.followText}, cb)
			}
			if cb.text != tc.wantClipboard || string(sent) != tc.wantInput {
				t.Errorf("clipboard %q, sent %q; want clipboard %q, sent %q", cb.text, sent, tc.wantClipboard, tc.wantInput)
			}
		})
	}
}
