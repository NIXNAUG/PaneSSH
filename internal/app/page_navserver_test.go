package app

import "testing"

// The Terminal tab opens the page of a server, as a Metrics card does: the
// one shown last, else the only one. With several and none shown yet it
// shows the list.
func TestTerminalTabOpensServerPage(t *testing.T) {
	a, tt := newTestApp(t)
	web := savedHost(t, a, "web-01", "127.0.0.1")
	w := a.winState
	// Opening a server asks for its password, which the test does not give.
	cancel := func() {
		tt.Frame()
		if a.prompt != nil {
			mustClick(t, tt, "Cancel")
			tt.Frame()
		}
	}

	a.shellGo(shellMetricsTab)
	tt.Frame()
	mustClick(t, tt, "Terminal")
	tt.Frame()
	cancel()
	if w.shellView != shellViewServer || w.shellHost != web.ID {
		t.Fatalf("one server: view %d host %q", w.shellView, w.shellHost)
	}

	db := savedHost(t, a, "db-01", "127.0.0.1")
	b, _ := newTestApp(t)
	savedHost(t, b, "web-01", "127.0.0.1")
	savedHost(t, b, "db-01", "127.0.0.1")
	if id := b.navServer(""); id != "" {
		t.Fatalf("two servers, none shown: %q", id)
	}

	a.shellOpenServer(db.ID)
	cancel()
	a.shellGo(shellMetricsTab)
	tt.Frame()
	mustClick(t, tt, "Terminal")
	tt.Frame()
	cancel()
	if w.shellView != shellViewServer || w.shellHost != db.ID {
		t.Fatalf("last shown: view %d host %q", w.shellView, w.shellHost)
	}

	a.shellBack()
	tt.Frame()
	if w.shellView != shellViewPage || w.shellTab != shellTerminalsTab {
		t.Fatalf("back: view %d tab %d", w.shellView, w.shellTab)
	}
	if err := a.Store().Delete(db.ID); err != nil {
		t.Fatal(err)
	}
	a.shellGo(shellMetricsTab)
	tt.Frame()
	mustClick(t, tt, "Terminal")
	tt.Frame()
	cancel()
	if w.shellHost != web.ID {
		t.Fatalf("after the last one was removed: host %q", w.shellHost)
	}
}
