package app

import (
	"slices"
	"strings"
	"testing"

	"panessh/internal/data/assets"
)

func TestHostChoicesDisambiguateAfterMasking(t *testing.T) {
	a, _ := newTestApp(t)
	for _, addr := range []string{"10.0.1.1", "10.0.2.1"} {
		if _, err := a.store.Add(assets.Host{Name: "hop", Group: "Prod/Web", Address: addr, User: "u"}); err != nil {
			t.Fatal(err)
		}
	}
	names, ids := a.hostChoices()
	for _, h := range a.store.List() {
		if got := names[h.ID]; !strings.Contains(got, h.Group) || !strings.Contains(got, h.Target()) {
			t.Fatalf("choice %q missing group or target", got)
		}
	}
	a.settings.Privacy = true
	masked, after := a.hostChoices()
	if !slices.Equal(ids, after) || len(ids) != 2 || masked[ids[0]] == masked[ids[1]] {
		t.Fatalf("masked choices = %v for IDs %v, want distinct choices for %v", masked, after, ids)
	}
	for _, label := range masked {
		if strings.Contains(label, "10.0.") {
			t.Fatalf("unmasked choice %q", label)
		}
	}
}
