package keymap

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Printable are the keys that type a character, and the character.
var Printable = map[ui.Key][2]rune{
	ui.KeyMinus: {'-', '_'}, ui.KeyEqual: {'=', '+'}, ui.KeyComma: {',', '<'}, ui.KeyPeriod: {'.', '>'},
	ui.KeySlash: {'/', '?'}, ui.KeySemicolon: {';', ':'}, ui.KeyQuote: {'\'', '"'},
	ui.KeyBracketLeft: {'[', '{'}, ui.KeyBracketRight: {']', '}'}, ui.KeyBackslash: {'\\', '|'},
	ui.KeyBackquote: {'`', '~'}, ui.KeySpace: {' ', ' '},
	ui.Key0: {'0', ')'}, ui.Key1: {'1', '!'}, ui.Key2: {'2', '@'}, ui.Key3: {'3', '#'}, ui.Key4: {'4', '$'},
	ui.Key5: {'5', '%'}, ui.Key6: {'6', '^'}, ui.Key7: {'7', '&'}, ui.Key8: {'8', '*'}, ui.Key9: {'9', '('},
}

// Caps are the caps of a shortcut: the modifiers as macOS draws them
// there, by name elsewhere, then the key.
func Caps(goos string, mods ui.Modifiers, key ui.Key) []string {
	var out []string
	mac := goos == "darwin"
	for _, md := range []struct {
		mod       ui.Modifiers
		mac, name string
	}{{ui.Ctrl, "⌃", "Ctrl"}, {ui.Alt, "⌥", "Alt"}, {ui.Shift, "⇧", "Shift"}, {ui.Super, "⌘", "Super"}} {
		if mods&md.mod == 0 {
			continue
		}
		if mac {
			out = append(out, md.mac)
		} else {
			out = append(out, md.name)
		}
	}
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		out = append(out, string(rune('A'+key-ui.KeyA)))
	case key >= ui.Key0 && key <= ui.Key9:
		out = append(out, string(rune('0'+key-ui.Key0)))
	case key >= ui.KeyF1 && key <= ui.KeyF12:
		out = append(out, "F"+strconv.Itoa(int(key-ui.KeyF1)+1))
	case key == ui.KeySpace:
		out = append(out, "Space")
	case key == ui.KeyEnter && mac:
		out = append(out, "↩")
	case key == ui.KeyEnter:
		out = append(out, "Enter")
	case Printable[key][0] != 0:
		out = append(out, string(Printable[key][0]))
	case key == ui.KeyDelete && mac:
		out = append(out, "⌦")
	case key == ui.KeyDelete:
		out = append(out, "Del")
	case key == ui.KeyBackspace && mac:
		out = append(out, "⌫")
	case key == ui.KeyBackspace:
		out = append(out, "Backspace")
	case key == ui.KeyInsert:
		out = append(out, "Insert")
	case key == ui.KeyRight:
		out = append(out, "→")
	case key == ui.KeyEnd:
		out = append(out, "End")
	case key == ui.KeyTab:
		out = append(out, "Tab")
	}
	return out
}

// Text is a shortcut as a menu shows it on goos: "⌘K" on macOS,
// "Ctrl+Shift+K" elsewhere.
func Text(goos string, mods ui.Modifiers, key ui.Key) string {
	sep := "+"
	if goos == "darwin" {
		sep = ""
	}
	return strings.Join(Caps(goos, mods, key), sep)
}
