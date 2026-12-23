package termview

import (
	"testing"

	"panessh/internal/term/vt"
)

// TestPasteBytes checks what a paste sends: the text, bracketed when the
// program asked.
func TestPasteBytes(t *testing.T) {
	text := `/a\ b /c `
	if got := string(pasteBytes(text, vt.Modes{})); got != `/a\ b /c ` {
		t.Errorf("plain = %q", got)
	}
	if got := string(pasteBytes(text, vt.Modes{BracketedPaste: true})); got != "\x1b[200~/a\\ b /c \x1b[201~" {
		t.Errorf("bracketed = %q", got)
	}
}
