package app

import (
	"context"
	"errors"

	"panessh/internal/remote/session"
	"panessh/internal/term/termview"
)

// backlogLines is how much of the text tmux keeps above a pane is read as a
// terminal in it is scrolled back.
const backlogLines = 20000

// errNoPane is a pane asked for with no connection to ask on.
var errNoPane = errors.New("not connected")

// askPane is what lets terminal cn scroll back in tmux
// (termview.View.AskPane).
func (a *App) askPane(cn *conn) func(x, y int, text bool, answer func(termview.Pane, error)) {
	return func(x, y int, text bool, answer func(termview.Pane, error)) {
		client := cn.s.Client()
		tag, tagged := cn.s.Tag()
		if !tagged {
			tag = ""
		}
		var in string
		if mark := cn.tmuxMark(); mark != nil {
			in = mark.id
		}
		go func() {
			pane, err := termview.Pane{}, errNoPane
			switch {
			case client == nil:
			case tag == "" && in == "":
				err = nil // in no session, as far as anyone can tell
			default:
				lines := 0
				if text {
					lines = backlogLines
				}
				ctx, cancel := context.WithTimeout(context.Background(), tmuxTimeout)
				var p session.TmuxPane
				p, _, err = session.TmuxPaneOf(ctx, client, tag, in, x, y, lines)
				cancel()
				pane = termview.Pane{X: p.X, Y: p.Y, Cols: p.Cols, Rows: p.Rows, Lines: min(p.History, backlogLines), Full: p.Full, Text: p.Text}
			}
			a.post(func() {
				if a.conns[cn.id] == cn {
					answer(pane, err)
				}
			})
		}()
	}
}
