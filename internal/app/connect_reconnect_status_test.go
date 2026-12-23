package app

import (
	"testing"
	"time"

	"panessh/internal/data/assets"
	"panessh/internal/remote/session"
	"panessh/locales"
)

func TestReconnectStatusSummary(t *testing.T) {
	a := &App{}
	m := locales.In("en")
	now := time.Now()
	for _, tc := range []struct {
		name   string
		status session.Status
		want   string
	}{
		{"host summary", session.Status{State: session.Reconnecting}, m.FwdStateReconnecting()},
		{"scheduled", session.Status{State: session.Reconnecting, Attempt: 4, Retry: now.Add(8 * time.Second)}, m.StateReconnecting("8", "4")},
		{"dialing", session.Status{State: session.Reconnecting, Attempt: 4, Retry: now.Add(-time.Second)}, m.StateReconnecting("0", "4")},
		{"pre-connect", session.Status{State: session.Reconnecting, PreConnect: true}, m.StatePreConnect()},
	} {
		if got := a.statusText(m, assets.Host{}, tc.status, now); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
