// Package pycomplete completes the Python code edited on a server, with Jedi
// run there by the interpreter of the file's project: it knows the modules
// that interpreter has installed, and what the names of the code are. Jedi and
// a helper that asks it are put in a folder of the user's cache on the server
// the first time.
package pycomplete

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"panessh/internal/remote/session"
)

//go:generate sh pack.sh

//go:embed helper.tar.gz
var helper []byte

// helperName names the folder of this version of the helper.
var helperName = func() string {
	sum := sha256.Sum256(helper)
	return "python-" + hex.EncodeToString(sum[:6])
}()

// ErrNoPython is a server without a Python the helper runs on.
var ErrNoPython = errors.New("pycomplete: no Python 3.6 or later")

const (
	readyTimeout = 30 * time.Second
	askTimeout   = 20 * time.Second
	// maxAnswer bounds a line of the helper's.
	maxAnswer = 8 << 20
)

// pickScript prints the interpreter of the file $1, whose code imports the
// modules after $2, then whether the helper $2 is there: of the interpreters
// found, a virtual environment above the file, one that runs a program in the
// file's folder, those of Conda, and the system's, the first of those with the
// most of the modules installed.
const pickScript = `f=$1; h=$2; shift 2
c=${XDG_CACHE_HOME:-$HOME/.cache}/panessh/$h
list() {
  d=$(dirname "$f")
  while :; do
    for n in .venv venv env .env; do
      [ -x "$d/$n/bin/python" ] && echo "$d/$n/bin/python"
    done
    [ "$d" = / ] || [ "$d" = "$HOME" ] || [ "$d" = . ] && break
    d=$(dirname "$d")
  done
  d=$(dirname "$f")
  if [ -r /proc/self/exe ] && command -v pgrep >/dev/null 2>&1; then
    for p in $(pgrep -u "$(id -u)" python 2>/dev/null | head -n 64); do
      w=$(readlink "/proc/$p/cwd" 2>/dev/null) || continue
      [ "$w" != / ] && [ "$w" != "$HOME" ] || continue
      case $d/ in "$w"/*) readlink "/proc/$p/exe" 2>/dev/null;; esac
    done
  fi
  [ -n "$CONDA_PREFIX" ] && echo "$CONDA_PREFIX/bin/python"
  [ -r "$HOME/.conda/environments.txt" ] && while IFS= read -r e; do echo "$e/bin/python"; done < "$HOME/.conda/environments.txt"
  for b in "$HOME/miniconda3" "$HOME/anaconda3" "$HOME/miniforge3" "$HOME/mambaforge" "$HOME/micromamba" /opt/conda /opt/miniconda3 /opt/anaconda3; do
    [ -x "$b/bin/python" ] || [ -d "$b/envs" ] || continue
    echo "$b/bin/python"
    for e in "$b"/envs/*/bin/python; do echo "$e"; done
  done
  command -v python3
  command -v python
  echo /usr/local/bin/python3
  echo /usr/bin/python3
}
count() {
  n=0
  r=$(dirname "$(dirname "$1")")
  for m in $mods; do
    for s in "$r"/lib/python3*/site-packages "$r"/lib/python3*/dist-packages "$r"/lib/python3/dist-packages "$r"/local/lib/python3*/dist-packages "$HOME"/.local/lib/python3*/site-packages; do
      if [ -e "$s/$m" ] || [ -e "$s/$m.py" ]; then n=$((n + 1)); break; fi
    done
  done
  echo $n
}
mods="$*"
best=; most=-1; seen=" "
IFS='
'
for p in $(list 2>/dev/null); do
  unset IFS
  case $seen in *" $p "*) continue;; esac
  seen="$seen$p "
  [ -x "$p" ] || continue
  n=$(count "$p")
  [ "$n" -gt "$most" ] || continue
  "$p" -I -c 'import sys; sys.exit(sys.version_info < (3, 6))' >/dev/null 2>&1 || continue
  best=$p; most=$n
done
[ -n "$best" ] || exit 0
echo "$best"
[ -f "$c/helper.py" ] && echo have || echo need`

// putScript unpacks the helper $1 from its input, whole or not at all, and
// removes those of versions not used for a month.
const putScript = `c=${XDG_CACHE_HOME:-$HOME/.cache}/panessh
t=$c/$1.$$
umask 077
mkdir -p "$t" && tar -xzf - -C "$t" || { rm -rf "$t"; exit 1; }
if [ -f "$c/$1/helper.py" ]; then rm -rf "$t"; else rm -rf "$c/$1" && mv "$t" "$c/$1"; fi
find "$c" -maxdepth 1 -name "python-*" ! -name "$1" -mtime +30 -exec rm -rf {} + 2>/dev/null
[ -f "$c/$1/helper.py" ]`

// runScript runs the helper $1 with the interpreter $2.
const runScript = `cd / && exec "$2" -I -u "${XDG_CACHE_HOME:-$HOME/.cache}/panessh/$1/helper.py"`

// Item is a name that completes the code: Kind is Jedi's, as function,
// class, module, instance, statement, param, property, keyword or path, ""
// when it is not known.
type Item struct {
	Name, Kind string
}

// UnmarshalJSON reads the pair the helper writes.
func (it *Item) UnmarshalJSON(b []byte) error {
	var p [2]string
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	it.Name, it.Kind = p[0], p[1]
	return nil
}

// Pick is the interpreter for the file p of the server, whose code imports
// modules, and whether the helper is on the server.
func Pick(ctx context.Context, client *ssh.Client, p string, modules []string) (python string, have bool, err error) {
	if session.WindowsServer(client) || !path.IsAbs(p) {
		return "", false, ErrNoPython
	}
	var out bytes.Buffer
	args := append([]string{p, helperName}, slices.DeleteFunc(slices.Clone(modules), func(m string) bool { return !moduleName.MatchString(m) })...)
	if err := session.Exec(ctx, client, script(pickScript, args...), &out, nil); err != nil {
		return "", false, err
	}
	python, rest, _ := strings.Cut(strings.TrimSpace(out.String()), "\n")
	if !path.IsAbs(python) {
		return "", false, ErrNoPython
	}
	return python, strings.TrimSpace(rest) == "have", nil
}

var moduleName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// script is the command that runs a script under sh, args its $1 ….
func script(s string, args ...string) string {
	cmd := "sh -c " + quote(s) + " _"
	for _, a := range args {
		cmd += " " + quote(a)
	}
	return cmd
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// Server is the helper running on a server.
type Server struct {
	cancel context.CancelFunc
	in     io.WriteCloser
	done   chan struct{} // closed once it ended

	mu   sync.Mutex
	next int
	wait map[int]chan answer
}

type answer struct {
	ID    int    `json:"id"`
	Items []Item `json:"items"`
	Err   string `json:"err"`
	Ready bool   `json:"ready"`
}

type request struct {
	ID     int    `json:"id"`
	Path   string `json:"path"`
	Source string `json:"src"`
	Line   int    `json:"line"`
	Col    int    `json:"col"`
}

// Start runs the helper with the interpreter python (Pick), put on the server
// first unless it is there. It ends with Close, or with the connection.
func Start(ctx context.Context, client *ssh.Client, python string, have bool) (*Server, error) {
	if !have {
		if err := put(ctx, client); err != nil {
			return nil, err
		}
	}
	sess, err := client.NewSession()
	if err != nil {
		return nil, err
	}
	in, err := sess.StdinPipe()
	if err != nil {
		sess.Close()
		return nil, err
	}
	out, err := sess.StdoutPipe()
	if err != nil {
		sess.Close()
		return nil, err
	}
	if err := sess.Start(script(runScript, helperName, python)); err != nil {
		sess.Close()
		return nil, err
	}
	life, cancel := context.WithCancel(context.Background())
	s := &Server{cancel: cancel, in: in, done: make(chan struct{}), wait: map[int]chan answer{}}
	ready := make(chan struct{})
	go func() {
		<-life.Done()
		in.Close()
		sess.Close()
	}()
	go s.read(out, ready)
	ctx, stop := context.WithTimeout(ctx, readyTimeout)
	defer stop()
	select {
	case <-ready:
		return s, nil
	case <-s.done:
		s.Close()
		return nil, errors.New("pycomplete: the helper did not start")
	case <-ctx.Done():
		s.Close()
		return nil, ctx.Err()
	}
}

// put unpacks the helper on the server.
func put(ctx context.Context, client *ssh.Client) error {
	sess, err := client.NewSession()
	if err != nil {
		return err
	}
	defer sess.Close()
	stop := context.AfterFunc(ctx, func() { sess.Close() })
	defer stop()
	sess.Stdin = bytes.NewReader(helper)
	if err := sess.Run(script(putScript, helperName)); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	return nil
}

func (s *Server) read(out io.Reader, ready chan struct{}) {
	defer close(s.done)
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64*1024), maxAnswer)
	for sc.Scan() {
		var a answer
		if json.Unmarshal(sc.Bytes(), &a) != nil {
			continue
		}
		if a.Ready {
			select {
			case <-ready:
			default:
				close(ready)
			}
			continue
		}
		s.mu.Lock()
		// The helper answers the last one asked: those before go without.
		for id, ch := range s.wait {
			if id <= a.ID {
				if id == a.ID {
					ch <- a
				} else {
					close(ch)
				}
				delete(s.wait, id)
			}
		}
		s.mu.Unlock()
	}
}

// Close ends the helper.
func (s *Server) Close() { s.cancel() }

// Ended reports whether the helper is gone.
func (s *Server) Ended() bool {
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}

func (s *Server) send(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.in.Write(append(b, '\n'))
	return err
}

// Warm has the helper read modules, which the file p imports, before they are
// asked for: a large one takes seconds the first time.
func (s *Server) Warm(p string, modules []string) {
	if len(modules) > 0 {
		s.send(map[string]any{"path": p, "warm": modules})
	}
}

// ErrDropped is a question another was asked after, before its answer.
var ErrDropped = errors.New("pycomplete: asked again")

// Complete is what may stand at the column col, in characters from 0, of the
// line line, from 1, of the code source of the file p.
func (s *Server) Complete(ctx context.Context, p, source string, line, col int) ([]Item, error) {
	ch := make(chan answer, 1)
	s.mu.Lock()
	s.next++
	id := s.next
	s.wait[id] = ch
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.wait, id)
		s.mu.Unlock()
	}()
	if err := s.send(request{ID: id, Path: p, Source: source, Line: line, Col: col}); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	select {
	case a, ok := <-ch:
		switch {
		case !ok:
			return nil, ErrDropped
		case a.Err != "":
			return nil, errors.New(a.Err)
		}
		return a.Items, nil
	case <-s.done:
		return nil, io.ErrUnexpectedEOF
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
