package session

import (
	"bytes"
	"context"
	"sync"

	"panessh/internal/remote/xfer"
)

// marker is a transfer in what the shell prints: it starts at "<<X>>"
// and ends after "<<END>>".
type marker struct {
	mu      sync.Mutex
	got     bytes.Buffer
	running chan struct{}
	ended   chan error
	reply   string
}

func newMarker(reply string) *marker {
	return &marker{running: make(chan struct{}, 4), ended: make(chan error, 4), reply: reply}
}

func (m *marker) find(p []byte) (int, func(context.Context, xfer.Conn) []byte) {
	i := bytes.Index(p, []byte("<<X>>"))
	if i < 0 {
		return -1, nil
	}
	return i, m.run
}

func (m *marker) run(ctx context.Context, c xfer.Conn) []byte {
	m.running <- struct{}{}
	c.Write([]byte(m.reply))
	buf := make([]byte, 64)
	var all []byte
	for {
		n, err := c.Read(buf)
		all = append(all, buf[:n]...)
		if i := bytes.Index(all, []byte("<<END>>")); i >= 0 {
			m.mu.Lock()
			m.got.Write(all[:i+7])
			m.mu.Unlock()
			m.ended <- nil
			return all[i+7:]
		}
		if err != nil {
			m.ended <- err
			return nil
		}
	}
}

func (m *marker) carried() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.got.String()
}
