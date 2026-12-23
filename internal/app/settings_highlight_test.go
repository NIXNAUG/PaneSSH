package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"panessh/internal/term/vt"
	"panessh/locales"
)

// TestHighlightSettings: the Terminal settings turn the highlighting and
// its built-in rules on and off, add the user's own rules, which match
// first, and refuse an invalid one; the panes follow.
func TestHighlightSettings(t *testing.T) {
	srv, _ := startScript(t, "ERROR boom")
	a, tt := newTestApp(t)
	tt.SetSize(1300, 900)
	cn := connected(t, a, tt, srv)
	waitFor(t, tt, "the output", func() bool {
		tt.Frame()
		return cn.tv.Snap.Lines != nil && cn.tv.Snap.Lines[0].Cells[0].FG == vt.Indexed(1)
	})

	a.openSettings(prefTerminal)
	tt.Frame()
	a.openHighlightRule(-1)
	tt.Frame()
	if !a.hlEditing {
		t.Fatal("no rule sheet")
	}
	m := locales.In("en")
	a.hlForm.rule.Pattern, a.hlForm.rule.Regex = "(", true
	a.saveHighlightRule(m)
	tt.Frame()
	if !a.hlEditing || a.hlForm.err != "Invalid regular expression: error parsing regexp: missing closing ): `(`" {
		t.Fatalf("invalid rule saved: %v %q %q", a.hlEditing, a.hlForm.err, a.hlForm.rule.Pattern)
	}
	a.hlForm.rule.Pattern, a.hlForm.rule.Regex, a.hlForm.rule.Color = "boom", false, 5
	a.saveHighlightRule(m)
	tt.Frame()
	if a.hlEditing || len(a.settings.Highlight.Rules) != 1 {
		t.Fatalf("rule not saved: %+v", a.settings.Highlight.Rules)
	}
	b, _ := os.ReadFile(filepath.Join(a.p.DataDir, "settings.json"))
	if !strings.Contains(string(b), `"pattern": "boom"`) {
		t.Errorf("settings file %s", b)
	}

	a.page = pageWorkspace
	tt.Frame()
	if c := cn.tv.Snap.Lines[0].Cells[6]; c.FG != vt.Indexed(5) {
		t.Errorf("the rule's match drawn %+v", c)
	}

	s := a.Settings()
	s.Highlight.PresetsOff = []string{"errors"}
	if err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if c := cn.tv.Snap.Lines[0].Cells[0]; !c.FG.IsDefault() {
		t.Errorf("errors off, drawn %+v", c)
	}
	s = a.Settings()
	s.Highlight.On = false
	if err := a.ApplySettings(s); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if c := cn.tv.Snap.Lines[0].Cells[6]; !c.FG.IsDefault() || a.highlighter() != nil {
		t.Errorf("off, drawn %+v", c)
	}
}
