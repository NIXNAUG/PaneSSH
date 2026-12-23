package netproxy

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"panessh/internal/remote/sshtest"
)

// echo serves one line back, upper-cased, per connection.
func echo(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				line, _ := bufio.NewReader(c).ReadString('\n')
				io.WriteString(c, strings.ToUpper(line))
			}()
		}
	}()
	return l.Addr().String()
}

func roundTrip(t *testing.T, c net.Conn) string {
	t.Helper()
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	io.WriteString(c, "hello\n")
	line, err := bufio.NewReader(c).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	return line
}

func socks4(t *testing.T, addr string, req []byte) (byte, net.Conn) {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	c.SetDeadline(time.Now().Add(5 * time.Second))
	c.Write(req)
	var rep [8]byte
	if _, err := io.ReadFull(c, rep[:]); err != nil {
		t.Fatal(err)
	}
	return rep[1], c
}

func isTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// isReset reports a TCP reset. Unix surfaces ECONNRESET. Windows surfaces
// WSAECONNRESET (10054); syscall.ECONNRESET there is an invented value
// and is not what the socket returns.
func isReset(err error) bool {
	var n syscall.Errno
	return errors.As(err, &n) && (n == syscall.ECONNRESET || n == 10054)
}

// eagerProxy answers CONNECT with the 200 and the target's first bytes
// (an SSH banner) in a single write, as a proxy forwarding at once can.
func eagerProxy(t *testing.T, target string) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				br := bufio.NewReader(c)
				if _, err := http.ReadRequest(br); err != nil {
					return
				}
				up, err := net.Dial("tcp", target)
				if err != nil {
					return
				}
				defer up.Close()
				ur := bufio.NewReader(up)
				banner, err := ur.ReadString('\n')
				if err != nil {
					return
				}
				if _, err := io.WriteString(c, "HTTP/1.1 200 Connection established\r\n\r\n"+banner); err != nil {
					return
				}
				go io.Copy(up, br)
				io.Copy(c, ur)
			}()
		}
	}()
	return l.Addr().String()
}

func TestHTTPConnectKeepsEarlyBytes(t *testing.T) {
	srv, err := sshtest.Start("127.0.0.1:0", "demo", "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	d := &Dialer{Kind: HTTP, Addr: eagerProxy(t, srv.Addr)}
	cfg := &ssh.ClientConfig{
		User:            "demo",
		Auth:            []ssh.AuthMethod{ssh.Password("secret")},
		HostKeyCallback: ssh.FixedHostKey(srv.HostKey.PublicKey()),
		Timeout:         5 * time.Second,
	}
	for i := range 30 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		conn, err := d.DialContext(ctx, "tcp", srv.Addr)
		cancel()
		if err != nil {
			t.Fatalf("dial %d: %v", i, err)
		}
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		sc, chans, reqs, err := ssh.NewClientConn(conn, srv.Addr, cfg)
		if err != nil {
			conn.Close()
			t.Fatalf("handshake %d: %v", i, err)
		}
		ssh.NewClient(sc, chans, reqs).Close()
	}
}
