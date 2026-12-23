package app

import "panessh/internal/term/vt"

// recordTarget is a terminal whose program keeps what it is sent.
type recordTarget struct {
	term *vt.Terminal
	out  *[]byte
}

func (r recordTarget) Terminal() *vt.Terminal { return r.term }
func (r recordTarget) Resize(cols, rows int)  { r.term.Resize(cols, rows) }
func (r recordTarget) Write(b []byte) (int, error) {
	*r.out = append(*r.out, b...)
	return len(b), nil
}

// paintTarget is a terminal with no program.
type paintTarget struct{ term *vt.Terminal }

func (p paintTarget) Terminal() *vt.Terminal    { return p.term }
func (p paintTarget) Resize(cols, rows int)     { p.term.Resize(cols, rows) }
func (p paintTarget) Write([]byte) (int, error) { return 0, nil }
