package app

// What the tests share.

import (
	"net"
	"testing"

	"panessh/internal/data/assets"
	"panessh/internal/data/layout"
	"panessh/internal/ui/kit"
)

// paneNode is the node of the pane showing a session, 0 for none.
func (a *App) paneNode(id int) int {
	if _, n := a.ws.Locate(id); n != nil {
		return n.ID
	}
	return 0
}

func (a *App) closeTab(t *layout.Tab) {
	a.closeItems(t.Items())
}

func addGroupedHost(t *testing.T, a *App, name, group string) assets.Host {
	t.Helper()
	h, err := a.store.Add(assets.Host{Name: name, Address: name, User: "u", Group: group})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// menuLabels are the labels of entries, "-" for separators, as a test
// reads a menu.
func menuLabels(entries []kit.MenuEntry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.Sep {
			out = append(out, "-")
		} else {
			out = append(out, e.Label)
		}
	}
	return out
}

func freeTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}
