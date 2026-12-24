package app

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"panessh/internal/remote/pycomplete"
	"panessh/internal/ui/complete"
)

// TestEditorCompletes: what is typed is completed from the names of the files
// open, Enter taking the one chosen, or ending the line once a word is typed
// to its end; not when the settings say so.
func TestEditorCompletes(t *testing.T) {
	skipWindowsSFTP(t)
	a, tt, fc, root := filesPane(t)
	wins := fakeWindows(a)
	write(t, filepath.Join(root, "train.py"), "learning_rate = 1\n")
	write(t, filepath.Join(root, "util.py"), "warmup_steps = 1\n")
	a.refreshSides(fc)
	waitFor(t, tt, "listing", func() bool { return tt.HasText("train.py") && tt.HasText("util.py") })
	editorOn(t, a, tt, "util.py")
	_, et, ec := openedWindow(t, a, tt, wins, 1)
	editorOn(t, a, tt, "train.py")
	waitFor(t, et, "second tab", func() bool { return len(ec.ed.tabs) == 2 && shown(ec).name == "train.py" })
	et.Frame()
	st := shown(ec).st
	st.Select(st.Buffer.Len(), st.Buffer.Len())
	et.Frame()
	et.Type("lea")
	et.Frame()
	if !et.HasText("learning_rate") {
		t.Fatalf("no completion for what is typed: %q", et.Texts())
	}
	et.Key(0, ui.KeyEnter)
	et.Frame()
	et.Key(0, ui.KeyEnter)
	et.Type("warm")
	et.Frame()
	et.Key(0, ui.KeyTab)
	et.Frame()
	if got, want := st.Buffer.String(), "learning_rate = 1\nlearning_rate\nwarmup_steps"; got != want {
		t.Fatalf("completed to %q, want %q", got, want)
	}
	// Typed to its end, with longer ones left: the line ends.
	et.Key(0, ui.KeyEnter)
	et.Type("pass")
	et.Frame()
	et.Key(0, ui.KeyEnter)
	et.Frame()
	if got, want := st.Buffer.String(), "learning_rate = 1\nlearning_rate\nwarmup_steps\npass\n"; got != want {
		t.Fatalf("after a whole word %q, want %q", got, want)
	}
	s := a.settings
	s.EditorCompletion = false
	a.ApplySettings(s)
	et.Frame()
	et.Type("lea")
	et.Frame()
	et.Key(0, ui.KeyEnter)
	if got := st.Buffer.Line(4); got != "lea" {
		t.Errorf("completed to %q with completion off", got)
	}
}

func TestPythonItems(t *testing.T) {
	items := []pycomplete.Item{{Name: "__init__", Kind: "function"}, {Name: "_hidden", Kind: "statement"}, {Name: "add", Kind: "function"}, {Name: "MAX", Kind: "statement"}, {Name: "lr", Kind: "statement"}}
	near := []editor.Completion{{Label: "lr"}}
	var got []string
	for _, it := range pythonItems(items, complete.Place{Dot: true}, near) {
		got = append(got, it.Label)
	}
	if want := []string{"lr", "add", "MAX", "_hidden", "__init__"}; !slices.Equal(got, want) {
		t.Errorf("in the order %v, want %v", got, want)
	}
	if pythonKind(items[2], true) != editor.CompletionMethod || pythonKind(items[3], false) != editor.CompletionConstant || pythonKind(items[4], true) != editor.CompletionField {
		t.Error("the kinds are wrong")
	}
}

// TestStillTyping: names that come late show only where they were asked for.
func TestStillTyping(t *testing.T) {
	const text = "x = 1\nnp.z"
	p := complete.At(text, len(text), nil)
	for _, c := range []struct {
		now  string
		word string
		ok   bool
	}{
		{"x = 1\nnp.z", "z", true}, {"x = 1\nnp.zer", "zer", true}, {"x = 1\nnp.zeros(", "", false},
		{"x = 1\nnp", "", false}, {"x = 1\nxx.zer", "", false},
	} {
		st := &editor.State{Buffer: editor.NewBuffer(c.now)}
		st.Select(len(c.now), len(c.now))
		if word, ok := stillTyping(st, text, p); ok != c.ok || ok && word != c.word {
			t.Errorf("%q: %q %v", c.now, word, ok)
		}
	}
}
