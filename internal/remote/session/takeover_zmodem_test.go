package session

import (
	"panessh/internal/remote/xfer/xfertest"
)

// pipeStream is a shell whose other end a test drives as a server.
type pipeStream struct{ e, server *xfertest.End }

func (p pipeStream) Read(b []byte) (int, error)  { return p.e.Read(b) }
func (p pipeStream) Write(b []byte) (int, error) { return p.e.Write(b) }
func (p pipeStream) Close() error                { p.e.Close(); p.server.Close(); return nil }
func (p pipeStream) Resize(int, int) error       { return nil }
