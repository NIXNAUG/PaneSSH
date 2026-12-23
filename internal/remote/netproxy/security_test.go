package netproxy

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestOutboundHTTPHeaderLimit(t *testing.T) {
	server, client := net.Pipe()
	defer client.Close()
	go func() {
		defer server.Close()
		http.ReadRequest(bufio.NewReader(server))
		io.WriteString(server, "HTTP/1.1 200 OK\r\nX: "+strings.Repeat("a", maxHTTPHeaderBytes))
	}()
	client.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := httpConnect(client, "example.test:22", "", ""); !errors.Is(err, ErrHandshakeTooLarge) {
		t.Fatalf("got %v", err)
	}
}

type noDeadlineConn struct{ net.Conn }

func (c noDeadlineConn) SetDeadline(time.Time) error      { return errors.ErrUnsupported }
func (c noDeadlineConn) SetReadDeadline(time.Time) error  { return errors.ErrUnsupported }
func (c noDeadlineConn) SetWriteDeadline(time.Time) error { return errors.ErrUnsupported }
