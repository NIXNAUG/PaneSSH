package app

import (
	"strings"
	"testing"
	"time"

	"panessh/internal/secret/keychain"
	"panessh/locales"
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

// The wishes pop up now and then in the theme they belong to, until turned
// off or the holidays are over.
func TestNewYearWishes(t *testing.T) {
	a, tt := appIn(t, t.TempDir(), nil)
	until, at := newYearUntil, newYearAt
	t.Cleanup(func() { newYearUntil, newYearAt = until, at })
	newYearUntil, newYearAt = tt.Now().Add(24*time.Hour), tt.Now().Add(12*time.Hour)
	shown := func() string {
		tt.Frame()
		for _, w := range newYearWishes(locales.In("en")) {
			if tt.HasText(w) {
				return w
			}
		}
		return ""
	}
	pass := func(d time.Duration) {
		tt.Advance(d)
		tt.Frame()
	}
	if w := shown(); w != "" {
		t.Fatalf("%q shows at once", w)
	}
	pass(wishFirst + time.Second)
	first := shown()
	if first == "" {
		t.Fatal("no wish")
	}
	pass(wishLasts + time.Second)
	if w := shown(); w != "" {
		t.Fatalf("%q stays", w)
	}
	next := ""
	for left := wishSoonest + wishSpread; next == "" && left > -wishLasts; left -= wishLasts / 2 {
		pass(wishLasts / 2)
		next = shown()
	}
	if next == "" || next == first {
		t.Fatalf("the next wish is %q after %q", next, first)
	}

	newYearAt = tt.Now().Add(5 * time.Second)
	tt.Frame()
	if !tt.HasText("5") {
		t.Error("midnight is not counted down to")
	}
	pass(5*time.Second + 100*time.Millisecond)
	if n := strings.Count(strings.Join(tt.Texts(), "\n"), "Happy New Year, 2027"); n != 2 {
		t.Errorf("midnight is greeted %d times beside the card", n-1)
	}

	set := a.Settings()
	set.NewYearQuiet = true
	if err := a.ApplySettings(set); err != nil {
		t.Fatal(err)
	}
	pass(wishFirst + time.Second)
	if w := shown(); w != "" {
		t.Errorf("turned off, %q shows", w)
	}
	set.NewYearQuiet, set.Skin = false, "default"
	if err := a.ApplySettings(set); err != nil {
		t.Fatal(err)
	}
	pass(wishFirst + time.Second)
	if w := shown(); w != "" {
		t.Errorf("%q shows in a theme without wishes", w)
	}
}
