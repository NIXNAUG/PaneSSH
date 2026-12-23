package policy

import "testing"

// TestTerminalGrades: a line typed into a local shell is graded as the
// shell command it is, a key by what it may do.
func TestTerminalGrades(t *testing.T) {
	eng := NewEngine()
	for _, tc := range []struct {
		tool, command string
		want          Risk
	}{
		{"terminal_send", "ls -la", RiskReadOnly},
		{"terminal_send", "rm -rf /", RiskCritical},
		{"terminal_send", "reload", RiskUnknown},
		{"terminal_key", "space", RiskReadOnly},
		{"terminal_key", "q", RiskReadOnly},
		{"terminal_key", "ctrl_c", RiskLow},
		{"terminal_key", "enter", RiskHigh},
		{"terminal_key", "f1", RiskUnknown},
	} {
		g := eng.Classify(Action{Where: Remote, Tool: tc.tool, Command: tc.command}, Scope{})
		if g.Risk != tc.want {
			t.Errorf("%s %q graded %v, want %v", tc.tool, tc.command, g.Risk, tc.want)
		}
	}
}
