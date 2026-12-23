package app

import (
	"slices"
	"testing"

	"panessh/internal/data/assets"
	"panessh/internal/ui/kit"
	"panessh/locales"
)

func TestHostGroupMenuSeparators(t *testing.T) {
	for _, grouped := range []bool{false, true} {
		a, _ := newTestApp(t)
		h, err := a.store.Add(assets.Host{Name: "web", Address: "web", User: "u"})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"No group", "-", "New group…"}
		if grouped {
			if err := a.store.AddGroup("Prod"); err != nil {
				t.Fatal(err)
			}
			want = []string{"No group", "-", "Prod", "-", "New group…"}
		}
		entries := a.hostEntries(locales.In("en"), h)
		i := slices.IndexFunc(entries, func(e kit.MenuEntry) bool { return e.Label == "Move to group" })
		if got := menuLabels(entries[i].Sub); !slices.Equal(got, want) {
			t.Fatalf("group menu %q, want %q", got, want)
		}
	}
}

// TestDropSubmenu: a server's menu opens its submenu as the pointer comes
// on to its entry, and choosing from it takes the host out of its
// group.
func TestDropSubmenu(t *testing.T) {
	a, tt := newTestApp(t)
	h, err := a.Store().Add(assets.Host{Name: "web", Address: "10.0.0.5", User: "root", Group: "Prod"})
	if err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.RightClick("web"); err != nil {
		t.Fatal(err)
	}
	tt.Move(600, 700)
	tt.Frame()
	if a.Menu.Sub != -1 {
		t.Fatal("submenu open before asked")
	}
	mv := mustFind(t, tt, "Move to group")
	tt.Move(mv.X+mv.W/2, mv.Y+mv.H/2)
	tt.Frame()
	tt.Frame()
	if a.Menu.Sub == -1 {
		t.Fatal("the submenu did not open on its entry")
	}
	mustClick(t, tt, "No group")
	if got, _ := a.Store().Get(h.ID); got.Group != "" {
		t.Errorf("group %q", got.Group)
	}
	if a.Menu.Key != "" {
		t.Error("the menu stayed open")
	}
}
