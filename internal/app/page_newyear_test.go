package app

import (
	"testing"
	"time"

	"panessh/internal/secret/keychain"
)

// The greeting shows on the metrics page until it is closed, for good, or
// until the holidays are over.
func TestNewYearGreeting(t *testing.T) {
	dir := t.TempDir()
	secrets := keychain.NewMemory()
	a, tt := appIn(t, dir, secrets)
	until := newYearUntil
	t.Cleanup(func() { newYearUntil = until })
	const title = "Happy New Year, 2027"

	newYearUntil = tt.Now().Add(-time.Hour)
	tt.Frame()
	if _, ok := tt.Find(title); ok {
		t.Fatal("greets after the holidays")
	}
	newYearUntil = tt.Now().Add(time.Hour)
	tt.Frame()
	if _, ok := tt.Find(title); !ok {
		t.Fatal("no greeting")
	}
	off := a.Settings()
	off.Skin = "default"
	if err := a.ApplySettings(off); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find(title); ok {
		t.Fatal("greets in a theme without a card for it")
	}
	off.Skin = "flow"
	if err := a.ApplySettings(off); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find(title); ok {
		t.Fatal("the greeting stays once closed")
	}
	if a.Settings().NewYearSeen != newYear {
		t.Fatal("closing the greeting is not kept")
	}
	a.Close()
	again, tt := appIn(t, dir, secrets)
	if _, ok := tt.Find(title); ok || again.Settings().NewYearSeen != newYear {
		t.Fatal("the greeting is back after a restart")
	}
}
