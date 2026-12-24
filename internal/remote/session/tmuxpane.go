package session

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"
)

// The text tmux keeps above the pane a terminal shows. tmux draws on the
// alternate screen, so a terminal has no scrollback of its own there: it asks
// tmux for the pane's, without entering its copy mode, which every terminal
// attached to the session would show.

// TmuxPane is the pane of a tmux session a terminal is over.
type TmuxPane struct {
	ID string
	// History is how many lines are above the pane.
	History int
	// Full is set while a program that draws the whole pane, as an editor,
	// runs in it: it scrolls its own text.
	Full bool
	// X, Y, Cols and Rows are where the pane is on the terminal's screen.
	X, Y, Cols, Rows int
	// Text is the pane's history then its screen, a line each with its
	// colors, when it was asked for: Lines of the history at the most.
	Text []byte
}

// tmuxPaneLimit bounds the text of a pane read, unpacked.
const tmuxPaneLimit = 64 << 20

// errTmuxPane is an answer of the pane script that is none.
var errTmuxPane = errors.New("session: bad answer from tmux")

// tmuxPaneScript prints where the pane is that the terminal tagged $1 shows
// at the column $3 and the row $4, its active one for -1, then, with $5 above
// 0, its text from that many lines above its screen on, packed where the
// server has gzip. The terminal is the tmux client whose environment holds
// the tag; on a server without Linux's /proc it is in the session $2. Nothing
// is printed for a terminal in no session. A pane still at a prompt has no
// text below the last line of its screen, which tmux prints all the same.
var tmuxPaneScript = strings.ReplaceAll(tmuxPrelude+`s=
if [ -n "$1" ] && [ -r /proc/self/environ ]; then
  t="`+TagEnv+`=$1"
  s=$(tmux -u list-clients -F "#{client_pid}{T}#{session_id}" 2>/dev/null | while IFS="{T}" read -r p i; do
    tr "\0" "\n" < "/proc/$p/environ" 2>/dev/null | grep -qx "$t" && echo "$i" && break
  done)
else
  s=$2
fi
[ -n "$s" ] || exit 0
top=0
set -- "$s" "$3" "$4" "$5" $(tmux -u display-message -p -t "$s:" "#{status} #{status-position} #{window_zoomed_flag}" 2>/dev/null)
if [ "$6" = top ]; then case $5 in on) top=1;; [2-5]) top=$5;; esac; fi
p=$(tmux -u display-message -p -t "$s:" "#{pane_id}")
if [ "$2" -ge 0 ] && [ "$7" != 1 ]; then
  y=$(($3 - top))
  q=$(tmux -u list-panes -t "$s:" -F "#{pane_id} #{pane_left} #{pane_top} #{pane_right} #{pane_bottom}" | while read -r i l t r b; do
    [ "$2" -ge "$l" ] && [ "$2" -le "$r" ] && [ "$y" -ge "$t" ] && [ "$y" -le "$b" ] && echo "$i" && break
  done)
  [ -n "$q" ] && p=$q
fi
f="@H #{pane_id} #{history_size} #{alternate_on} #{pane_left} #{pane_top} #{pane_width} #{pane_height} $top"
if [ "$4" -le 0 ]; then
  exec tmux -u display-message -p -t "$p" "$f"
elif command -v gzip >/dev/null 2>&1; then
  tmux -u display-message -p -t "$p" "$f" \; capture-pane -e -p -t "$p" -S "-$4" | gzip -1c
else
  exec tmux -u display-message -p -t "$p" "$f" \; capture-pane -e -p -t "$p" -S "-$4"
fi`, "{T}", "\t")

var tmuxPaneID = regexp.MustCompile(`^%[0-9]+$`)

// TmuxPaneOf reads the pane that the terminal tagged tag shows at the column
// x and the row y of its screen, or its active one for -1, with its text from
// lines lines above its screen on, none for 0. session is the session the
// terminal is in as far as is known, for a server that cannot tell. ok is
// false for a terminal in no tmux session, or on a server without tmux.
func TmuxPaneOf(ctx context.Context, client *ssh.Client, tag, session string, x, y, lines int) (p TmuxPane, ok bool, err error) {
	if session != "" && !tmuxIDOK(session) {
		return p, false, errTmuxArg
	}
	if x < 0 || y < 0 {
		x, y = -1, -1
	}
	out, err := runTmux(ctx, client, tmuxPaneScript, tag, session, strconv.Itoa(x), strconv.Itoa(y), strconv.Itoa(max(lines, 0)))
	if errors.Is(err, ErrNoTmux) {
		return p, false, nil
	}
	if err != nil {
		return p, false, err
	}
	return parseTmuxPane(out)
}

// parseTmuxPane reads the output of the pane script.
func parseTmuxPane(out []byte) (p TmuxPane, ok bool, err error) {
	if len(out) > 2 && out[0] == 0x1f && out[1] == 0x8b {
		z, err := gzip.NewReader(bytes.NewReader(out))
		if err != nil {
			return p, false, err
		}
		if out, err = io.ReadAll(io.LimitReader(z, tmuxPaneLimit)); err != nil {
			return p, false, err
		}
	}
	if len(out) == 0 {
		return p, false, nil
	}
	head, text, _ := bytes.Cut(out, []byte("\n"))
	f := strings.Fields(string(head))
	if len(f) != 9 || f[0] != "@H" || !tmuxPaneID.MatchString(f[1]) {
		return p, false, errTmuxPane
	}
	var n [7]int
	for i, s := range f[2:] {
		if n[i], err = strconv.Atoi(s); err != nil || n[i] < 0 {
			return p, false, errTmuxPane
		}
	}
	p = TmuxPane{ID: f[1], History: n[0], Full: n[1] != 0, X: n[2], Y: n[3] + n[6], Cols: n[4], Rows: n[5]}
	if p.Cols == 0 || p.Rows == 0 {
		return p, false, errTmuxPane
	}
	if len(text) > 0 {
		p.Text = text
	}
	return p, true, nil
}
