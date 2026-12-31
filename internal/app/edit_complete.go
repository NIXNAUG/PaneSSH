package app

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"golang.org/x/crypto/ssh"
	"panessh/internal/remote/pycomplete"
	"panessh/internal/ui/complete"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
)

// What completes the code typed in an editor: the names of the files open in
// it at once (complete.Names), and for Python on a server what Jedi, run there
// by the interpreter of the file's project, knows of it, as it comes
// (pycomplete).

const (
	pythonTimeout = 90 * time.Second
	// pythonAgain is how long after a helper ended, or did not start, another
	// is tried.
	pythonAgain = 30 * time.Second
)

// pythons are the helpers an editor window runs on its server, one for each
// interpreter its files belong to.
type pythons struct {
	mu     sync.Mutex
	ended  bool
	byPath map[string]*pyRun
}

type pyRun struct {
	mu  sync.Mutex
	srv *pycomplete.Server
}

// get is the helper for the file p, whose code imports the modules tops,
// started if need be.
func (y *pythons) get(ctx context.Context, client *ssh.Client, p string, tops []string) (*pycomplete.Server, error) {
	py, have, err := pycomplete.Pick(ctx, client, p, tops)
	if err != nil {
		return nil, err
	}
	y.mu.Lock()
	run := y.byPath[py]
	if run == nil {
		run = &pyRun{}
		if y.byPath == nil {
			y.byPath = map[string]*pyRun{}
		}
		y.byPath[py] = run
	}
	y.mu.Unlock()
	run.mu.Lock()
	defer run.mu.Unlock()
	if run.srv != nil && !run.srv.Ended() {
		return run.srv, nil
	}
	srv, err := pycomplete.Start(ctx, client, py, have)
	if err != nil {
		return nil, err
	}
	y.mu.Lock()
	defer y.mu.Unlock()
	if y.ended {
		srv.Close()
		return nil, context.Canceled
	}
	run.srv = srv
	return srv, nil
}

// close ends the helpers, and those still starting as they do.
func (y *pythons) close() {
	y.mu.Lock()
	defer y.mu.Unlock()
	y.ended = true
	for _, run := range y.byPath {
		// One starting holds run.mu; it finds ended set.
		if run.mu.TryLock() {
			if run.srv != nil {
				run.srv.Close()
			}
			run.mu.Unlock()
		}
	}
}

// editComplete is what completes the text of a tab.
type editComplete struct {
	srv      *pycomplete.Server
	starting bool
	tried    time.Time
	seq      int // counts what was asked, the last of which shows
	// selected is the completion chosen in the list shown, and chosen what it
	// would put in, "" without a list.
	selected int
	chosen   string
}

// closeTyped closes the list of completions as Enter is pressed on one typed
// to its end, for the key to end the line.
func (ed *editState) closeTyped(ev ui.InputEvent) {
	if ev.Kind != ui.InputKeyDown || ev.Key != ui.KeyEnter || ev.Mods != 0 || ed.complete.chosen == "" {
		return
	}
	text := ed.st.Buffer.Snapshot()
	at := ed.st.Cursor()
	line := text.LineStart(text.LineOf(at))
	if complete.At(text.Slice(line, at), at-line, nil).Word == ed.complete.chosen {
		ed.st.ShowCompletions(-1, nil)
		ed.complete.chosen = ""
	}
}

// readyComplete has the text of tab ed of editor cn completed as it is typed,
// unless the settings say not to.
func (a *App) readyComplete(cn *conn, ed *editState, tok theme.Tokens) {
	if !a.settings.EditorCompletion {
		ed.st.OnCompletion, ed.st.OnInput = nil, nil
		return
	}
	ed.complete.chosen = "" // unless the list shows, below
	if ed.st.OnCompletion == nil {
		ed.st.OnCompletion = func(r editor.CompletionRequest) { a.complete(cn, ed, r) }
		ed.st.OnInput = func(ev ui.InputEvent) bool {
			ed.closeTyped(ev)
			return false
		}
	}
	ed.st.RenderCompletions = func(c *ui.Context, panel ui.Element, m *editor.CompletionMenu) {
		ed.complete.selected, ed.complete.chosen = m.Selected(), completionList(c, panel, m, tok)
	}
	a.readyPython(cn, ed, time.Now())
}

// readyPython starts what completes the Python code of ed on its server, so
// that it is there once something is typed.
func (a *App) readyPython(cn *conn, ed *editState, now time.Time) {
	y := &ed.complete
	if cn.ed.local || ed.lang != "Python" || y.starting || y.srv != nil && !y.srv.Ended() || !y.tried.IsZero() && now.Sub(y.tried) < pythonAgain {
		return
	}
	client := cn.s.Client()
	if client == nil {
		return
	}
	y.srv, y.starting, y.tried = nil, true, now
	modules, tops := complete.Imports(ed.st.Buffer.String())
	runs, p := &cn.ed.pythons, ed.path
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), pythonTimeout)
		srv, err := runs.get(ctx, client, p, tops)
		cancel()
		if err == nil {
			srv.Warm(p, modules)
		}
		a.post(func() { y.srv, y.starting = srv, false })
	}()
}

// complete shows what completes the text of ed where r asks.
func (a *App) complete(cn *conn, ed *editState, r editor.CompletionRequest) {
	text, lang := ed.st.Buffer.String(), ed.st.Buffer.Language()
	p := complete.At(text, r.Offset, lang)
	y := &ed.complete
	y.seq++
	y.selected = 0
	if !r.Explicit && !complete.Offers(lang, p) {
		return
	}
	var others []string
	for _, t := range cn.ed.tabs {
		if t != ed && t.st != nil && t.lang == ed.lang {
			others = append(others, t.st.Buffer.String())
		}
	}
	near := complete.Names(text, p, lang, others)
	a.readyPython(cn, ed, time.Now())
	if y.srv == nil || p.Prose {
		ed.st.ShowCompletions(p.Start, near)
		return
	}
	if !p.Dot {
		ed.st.ShowCompletions(p.Start, near)
	}
	srv, seq := y.srv, y.seq
	go func() {
		items, err := srv.Complete(context.Background(), ed.path, text, p.Line+1, p.Col)
		a.post(func() {
			if y.seq != seq || y.selected != 0 {
				return
			}
			word, ok := stillTyping(ed.st, text, p)
			if !ok {
				return
			}
			out := pythonItems(items, p, near)
			if err != nil || len(out) == 0 {
				if !p.Dot {
					return
				}
				out = near
			}
			// Typed to the end meanwhile, or taken from the list.
			if word != p.Word && slices.ContainsFunc(out, func(it editor.Completion) bool { return it.Label == word }) {
				return
			}
			ed.st.ShowCompletions(p.Start, out)
		})
	}()
}

// stillTyping is the word the caret of st is after, and whether it is the one
// that was typed at the place p of text, typed on or not.
func stillTyping(st *editor.State, text string, p complete.Place) (string, bool) {
	sel := st.Selection()
	now := st.Buffer.Snapshot()
	if sel.Anchor != sel.Head || sel.Head < p.Start || sel.Head > now.Len() || sel.Head-p.Start > 256 {
		return "", false
	}
	line := now.LineStart(min(p.Line, now.LineCount()-1))
	if line > p.Start || now.Slice(line, p.Start) != text[line:p.Start] {
		return "", false
	}
	q := complete.At(now.Slice(line, sel.Head), sel.Head-line, nil)
	return q.Word, q.Start == p.Start-line
}

// pythonItems are the names Jedi gave for the place p, those near it in the
// code first, private ones last.
func pythonItems(items []pycomplete.Item, p complete.Place, near []editor.Completion) []editor.Completion {
	closest := map[string]int{}
	for i, it := range near {
		closest[it.Label] = i + 1
	}
	out := make([]editor.Completion, 0, len(items)+1)
	for _, it := range items {
		out = append(out, editor.Completion{Label: it.Name, Kind: pythonKind(it, p.Dot)})
	}
	if len(out) > 0 && !p.Dot {
		out = append(out, complete.Snippets("Python")...)
	}
	rank := func(it editor.Completion) int {
		switch i := closest[it.Label]; {
		case strings.HasPrefix(it.Label, "__") && !strings.HasPrefix(p.Word, "_"):
			return 3 << 20
		case strings.HasPrefix(it.Label, "_") && !strings.HasPrefix(p.Word, "_"):
			return 2 << 20
		case i > 0:
			return i
		}
		return 1 << 20
	}
	slices.SortStableFunc(out, func(a, b editor.Completion) int { return rank(a) - rank(b) })
	return out
}

// pythonKind is the kind of a name of Jedi's, one of an object's after a dot.
func pythonKind(it pycomplete.Item, dot bool) editor.CompletionKind {
	switch it.Kind {
	case "function":
		if dot {
			return editor.CompletionMethod
		}
		return editor.CompletionFunction
	case "class":
		return editor.CompletionType
	case "module", "namespace":
		return editor.CompletionModule
	case "keyword":
		return editor.CompletionKeyword
	case "path":
		return editor.CompletionText
	}
	switch {
	case len(it.Name) > 1 && strings.ToUpper(it.Name) == it.Name && strings.ToLower(it.Name) != it.Name:
		return editor.CompletionConstant
	case dot || it.Kind == "property":
		return editor.CompletionField
	}
	return editor.CompletionVariable
}

// completionRows is how many completions the list builds, and completionsHigh
// how many it shows at once.
const (
	completionRows  = 200
	completionsHigh = 9
)

// completionList is the list of completions, under the word typed, and returns
// the one chosen.
func completionList(c *ui.Context, panel ui.Element, m *editor.CompletionMenu, tok theme.Tokens) string {
	items := m.Items()
	if len(items) == 0 {
		return ""
	}
	if len(items) == 1 && items[0].Label == m.Prefix() && items[0].Snippet == nil {
		m.Close() // typed to its end
		return ""
	}
	font, code := m.Font(), m.Theme()
	high := m.LineHeight() + theme.Space(2)
	panel.Background(tok.Surface).Border(1, tok.Line).Radius(theme.RadiusControl).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.28)).
		Padding(theme.Space(1)).MinWidth(260).MaxWidth(520)
	panel.Children(func() {
		kit.FadeScroll(c, ui.Scroll(c.Key("completions")), nil).MaxHeight(high * completionsHigh).FillWidth().Children(func() {
			for i, it := range items[:min(len(items), completionRows)] {
				row := m.Item(i).Row().Justify(ui.Start).Gap(theme.Space(2)).AlignItems(ui.Center).Padding(0, theme.Space(2.5)).
					Radius(theme.RadiusControl - theme.Space(1)).Height(high).FillWidth()
				ink, dim := tok.Text, tok.TextMuted
				tint := code.TokenColor(it.Kind.Token())
				if i == m.Selected() {
					row.Background(tok.Accent)
					ink, dim, tint = tok.AccentText, tok.AccentText.Alpha(0.75), tok.AccentText
				}
				row.Children(func() {
					ui.Text(c, it.Kind.Icon()).Font("monospace").FontSize(font.Size).FontWeight(600).TextColor(tint).Width(theme.Space(5)).Shrink(0)
					ui.Text(c, it.Label).Font(font.Family).FontSize(font.Size).TextColor(ink).SingleLine().Shrink(1).MinWidth(0)
					if it.Detail != "" {
						ui.Text(c, it.Detail).FontSize(theme.Caption).TextColor(dim).SingleLine().Shrink(3).MinWidth(0).Grow(1).TextAlign(ui.End)
					}
				})
			}
		})
	})
	if it := items[m.Selected()]; it.Snippet == nil {
		return it.Label
	}
	return ""
}
