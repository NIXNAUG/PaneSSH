package termview

import (
	"bytes"
	"time"

	"github.com/egoist/mygo/ui"
	"panessh/internal/term/vt"
)

// A program that draws terminals of its own, tmux, does so on the alternate
// screen, which has no scrollback: the text that went off the top of one of
// its panes is kept by the program. The view asks for it (AskPane) as it is
// scrolled back, and shows it where the pane is, the rest of the screen going
// on as it is; the program does not know, and other terminals on it do not
// see. What the pane showed as the text was read stands still until the view
// is back at the bottom, or a key goes to the program.

// Pane is where on the screen such a program shows a pane, and the text it
// keeps of it. The zero Pane is no pane: what draws the screen, if anything,
// is another program.
type Pane struct {
	X, Y, Cols, Rows int
	// Lines is how many lines are above the pane.
	Lines int
	// Full is set while a program that draws the whole pane runs in it, as
	// an editor: the wheel is that program's.
	Full bool
	// Text is what is above the pane and in it, a line each with its colors,
	// when it was asked for.
	Text []byte
}

// How long what a pane was last told to be holds for the wheel: paneFresh as
// it is, and until paneStale while it is asked again; and how often how much
// is above it is asked while output comes: paneSoon while that is little, as
// each line then shows in the bar, else paneEvery, and paneHover as the
// pointer comes to it.
const (
	paneFresh = 2 * time.Second
	paneStale = 10 * time.Second
	paneSoon  = 3 * time.Second
	paneEvery = 30 * time.Second
	paneHover = 5 * time.Second
)

// paneTries is how often a program on the alternate screen is asked for a
// pane before it has none: tmux may not have its terminal yet as it starts.
const paneTries = 2

// backlog is the state of the text above a pane.
type backlog struct {
	alt bool // the alternate screen is on, as last drawn
	// told is set once pane was told, at the time at; tries counts the
	// answers that there is none.
	told  bool
	pane  Pane
	at    time.Time
	gen   uint64 // the output that had come by then
	tries int
	// asked is set while an answer is on its way, seq which one, asking for
	// the text when text is; turned are the lines the wheel turned meanwhile,
	// down positive.
	asked, text bool
	seq         int
	turned      int
	// term holds the text, once it is read; snap is what it shows.
	term *vt.Terminal
	snap vt.Snapshot
}

// on reports whether the screen is a program's that keeps a pane's text.
func (b *backlog) on() bool { return b.alt && b.told && b.pane.Cols > 0 }

// showing reports whether the view shows the text read of a pane, in place of
// the pane itself.
func (v *View) showing() bool { return v.back.term != nil }

// text is the terminal whose lines the view shows: what a pane's text was
// read into, else the program's own.
func (v *View) text() *vt.Terminal {
	if v.back.term != nil {
		return v.back.term
	}
	return v.target.Terminal()
}

// ask asks for the pane at the cell x, y of the screen, the active one for
// -1, with its text if text is set. An answer on its way is waited for.
func (v *View) ask(x, y int, text bool, now time.Time) {
	b := &v.back
	if v.AskPane == nil || b.asked {
		return
	}
	b.asked, b.text, b.at, b.gen = true, text, now, v.target.Terminal().Generation()
	b.seq++
	seq := b.seq
	v.AskPane(x, y, text, func(p Pane, err error) {
		if b.asked && b.seq == seq {
			v.answer(p, err)
		}
	})
}

// answer takes what AskPane told: the pane asked for, the zero Pane when there
// is none, or err when that could not be read. The lines the wheel turned
// since go through its text, or to the program running in it.
func (v *View) answer(p Pane, err error) {
	b := &v.back
	turned := b.turned
	b.asked, b.text, b.turned = false, false, 0
	if err != nil {
		if !v.showing() {
			v.Offset = 0
		}
		if !b.on() {
			// A server that cannot be asked: as if there was no pane.
			b.told = true
			b.tries++
			v.sendArrows(max(min(turned, maxTurned), -maxTurned))
		}
		return
	}
	b.told, b.pane = true, p
	b.pane.Text = nil
	if p.Cols <= 0 {
		b.tries++
	}
	if p.Cols <= 0 || p.Full {
		if !v.showing() {
			v.Offset = 0
			v.sendArrows(max(min(turned, maxTurned), -maxTurned))
		}
		return
	}
	// Text wanted but not asked for yet is as the next frame draws.
	if len(p.Text) > 0 && !v.showing() && (v.Offset > 0 || v.findWants) {
		v.showPane(p)
	}
}

// maxTurned bounds the arrows the wheel sends a program at once.
const maxTurned = 30

// showPane shows the text of p in place of the pane.
func (v *View) showPane(p Pane) {
	b := &v.back
	text := bytes.TrimSuffix(p.Text, []byte("\n"))
	t := vt.New(p.Cols, p.Rows)
	t.SetScrollback(max(bytes.Count(text, []byte("\n"))+1, 1))
	t.Write(bytes.ReplaceAll(text, []byte("\n"), []byte("\r\n")))
	t.WriteString("\x1b[?25l")
	live := v.First
	b.term = t
	t.SnapshotInto(&b.snap, 0)
	v.moveSelection(live, b.snap.First-p.Y, -p.X)
}

// leavePane shows the pane itself again, on the program's screen, whose first
// line is live.
func (v *View) leavePane(live int) {
	b := &v.back
	first := b.snap.First + b.snap.Offset - b.pane.Y
	b.term, b.snap, v.Offset = nil, vt.Snapshot{}, 0
	v.moveSelection(first, live, b.pane.X)
}

// startBack starts over as the program turns the alternate screen on or off,
// or the size of the screen changes and with it that of its panes.
func (v *View) startBack(alt bool) {
	if v.showing() {
		v.Selected, v.Selecting, v.dragScroll = false, false, 0
	}
	v.back = backlog{alt: alt, seq: v.back.seq}
	v.Offset = 0
}

// moveSelection has the selection on the same cells of a screen whose first
// line was from and is to now, its columns by cols further right; one that
// was not all on that screen goes.
func (v *View) moveSelection(from, to, cols int) {
	if !v.Selected && !v.Selecting {
		return
	}
	for _, p := range []*vt.Pos{&v.SelA, &v.SelB} {
		if p.Line < from || p.Line >= from+max(v.Rows, 1) {
			v.Selected, v.Selecting, v.dragScroll = false, false, 0
			return
		}
		p.Line, p.Col = p.Line-from+to, max(p.Col+cols, 0)
	}
}

// paintBack brings the pane's text up to the frame being drawn, of the
// program's screen snap: asks for what is wanted of it, and puts what the
// view shows of it into snap.
func (v *View) paintBack(snap *vt.Snapshot, now time.Time) {
	b := &v.back
	if !b.alt || v.AskPane == nil {
		return
	}
	if v.showing() && v.Offset == 0 && !v.Selecting && !v.findWants {
		v.leavePane(snap.First)
	}
	if !v.showing() {
		v.waitBack(now)
		if b.on() && !b.pane.Full {
			snap.Scrollback = b.pane.Lines
		}
		snap.Offset = v.Offset
		return
	}
	p := &b.pane
	b.term.SnapshotInto(&b.snap, v.Offset)
	v.Offset = b.snap.Offset
	for y, line := range b.snap.Lines {
		if y += p.Y; y < 0 || y >= len(snap.Lines) {
			continue
		}
		to := &snap.Lines[y]
		if p.X < len(to.Cells) {
			copy(to.Cells[p.X:], line.Cells)
		}
		to.Wrapped, to.Time = line.Wrapped, 0
	}
	snap.First, snap.Offset, snap.Scrollback = b.snap.First-p.Y, b.snap.Offset, b.snap.Scrollback
	snap.CursorVisible = false
}

// waitBack asks for what the view needs of the pane it shows, and keeps the
// view at the bottom unless its text is on the way.
func (v *View) waitBack(now time.Time) {
	b := &v.back
	switch {
	case !b.told:
		v.ask(-1, -1, false, now)
	case !b.on():
		if b.tries < paneTries && now.Sub(b.at) >= paneFresh {
			v.ask(-1, -1, false, now)
		}
	default:
		every := paneEvery
		if !b.pane.Full {
			v.Offset = min(v.Offset, b.pane.Lines)
			if v.Offset > 0 || v.findWants && b.pane.Lines > 0 {
				v.ask(-1, -1, true, now)
			}
			if b.pane.Lines < 10*b.pane.Rows {
				every = paneSoon
			}
		}
		if now.Sub(b.at) >= every && b.gen != v.target.Terminal().Generation() {
			v.ask(-1, -1, false, now)
		}
	}
	if !b.asked {
		v.Offset = 0
	}
}

// paneRow are the columns, from and to exclusive, that hold the lines shown
// on the row y of the screen: all of them, or while a pane's text shows those
// of the pane, none beside it.
func (v *View) paneRow(y int) (from, to int) {
	if !v.showing() {
		return 0, v.Cols
	}
	p := &v.back.pane
	if y < p.Y || y >= p.Y+p.Rows {
		return 0, 0
	}
	return p.X, min(p.X+p.Cols, v.Cols)
}

// rowMarks are the columns selected, from to to inclusive, and the matches on
// the row y of the screen, which shows line, the one numbered n.
func (v *View) rowMarks(y, n int, line vt.Line) (from, to int, marks []uint8) {
	a, z := v.paneRow(y)
	if a >= z {
		return 1, 0, nil
	}
	if line.Cells = line.Cells[min(a, len(line.Cells)):min(z, len(line.Cells))]; len(line.Cells) == 0 {
		return 1, 0, nil
	}
	from, to = v.rowSelection(n, line)
	if from <= to {
		from, to = from+a, min(to, z-a-1)+a
	}
	return from, to, v.rowMatches(n, a, z)
}

// hoverPane has the length of the bar asked again as the pointer comes to it.
func (v *View) hoverPane(now time.Time) {
	if b := &v.back; b.on() && !v.showing() && now.Sub(b.at) >= paneHover {
		v.ask(-1, -1, false, now)
	}
}

// inPane is the cell col, row of the screen as one of the lines shown, the
// closest of the pane's while its text shows.
func (v *View) inPane(col, row int) (int, int) {
	if !v.showing() {
		return col, row
	}
	p := &v.back.pane
	return max(0, min(col-p.X, p.Cols-1)), max(p.Y, min(row, p.Y+p.Rows-1))
}

// turn scrolls lines lines on the alternate screen, down for positive ones,
// with the pointer on the cell x, y: through the text of the pane there, or
// with the arrows a program that draws the screen itself moves by, as xterm's
// alternateScroll does.
func (v *View) turn(lines, x, y int, now time.Time) {
	b := &v.back
	if v.showing() {
		v.Offset = max(v.Offset-lines, 0)
		return
	}
	if v.Offset > 0 && !b.asked && b.on() {
		v.Offset = max(v.Offset-lines, 0) // as the bar was dragged
		return
	}
	if v.AskPane == nil || b.told && !b.on() && b.tries >= paneTries && !b.asked {
		v.sendArrows(lines)
		return
	}
	if b.asked && (b.text || !b.told) {
		// The answer says whose they are.
		b.turned += lines
		b.text = b.text || lines < 0
		v.Offset = max(v.Offset-lines, 0)
		return
	}
	age := now.Sub(b.at)
	switch {
	case b.on() && b.pane.Full && age < paneStale:
		v.sendArrows(lines)
		if age >= paneFresh {
			v.ask(x, y, false, now)
		}
	case b.on() && !b.pane.Full && lines > 0 && age < paneStale:
		if age >= paneFresh {
			v.ask(x, y, false, now)
		}
	default:
		b.asked = false // one on its way without the text is of no use
		b.turned = lines
		v.Offset = max(-lines, 0)
		v.ask(x, y, lines < 0, now)
	}
}

// sendArrows moves a program by lines lines, down for positive ones.
func (v *View) sendArrows(lines int) {
	k := ui.KeyDown
	if lines < 0 {
		k = ui.KeyUp
	}
	b, _ := EncodeKey(k, 0, v.target.Terminal().Modes())
	for range abs(lines) {
		v.target.Write(b)
	}
}
