package app

import (
	"strconv"

	"github.com/egoist/mygo/ui"
	"panessh/internal/data/assets"
	"panessh/internal/ui/kit"
	"panessh/internal/ui/theme"
)

// hostChoiceList keeps the same names across searches, favorites and
// selected hops. Only the IDs go into a select or a saved draft.
type hostChoiceList struct {
	store   *assets.Store
	rev     uint64
	privacy bool
	names   map[string]string
	ssh     []string
}

// hostChoices returns display names by ID and the SSH IDs in store order.
// Both are shared until the store or privacy mode changes.
func (a *App) hostChoices() (map[string]string, []string) {
	v := &a.hostOptions
	rev := a.store.Rev()
	if v.store == a.store && v.rev == rev && v.privacy == a.settings.Privacy {
		return v.names, v.ssh
	}
	hosts := a.store.List()
	names := make(map[string]string, len(hosts))
	count := make(map[string]int, len(hosts))
	var ssh []string
	for _, h := range hosts {
		name := h.Label()
		if h.Group != "" {
			name = h.Group + " / " + name
		}
		name = a.pv(name)
		names[h.ID] = name
		count[name]++

		ssh = append(ssh, h.ID)
	}
	// A target usually separates namesakes. Identical targets and masked
	// addresses can still coincide, so number those in store order.
	used := make(map[string]int)
	for _, h := range hosts {
		name := names[h.ID]
		if count[name] == 1 {
			continue
		}
		base := name + " · " + a.pv(h.Target())
		name = base
		for count[name] > 0 || used[name] > 0 {
			used[base]++
			name = base + " #" + strconv.Itoa(used[base])
		}
		used[name] = 1
		names[h.ID] = name
	}
	*v = hostChoiceList{store: a.store, rev: rev, privacy: a.settings.Privacy, names: names, ssh: ssh}
	return names, ssh
}

// hostLabel is a saved host's full name, or its ID if it is gone.
func (a *App) hostLabel(id string) string {
	names, _ := a.hostChoices()
	if name, ok := names[id]; ok {
		return name
	}
	return id
}

func (a *App) hostSelectContent(c *ui.Context, empty string) func(string) {
	return func(id string) {
		label := empty
		if id != "" {
			label = a.hostLabel(id)
		}
		ui.Text(c, label).FontSize(theme.Body).TextColor(kit.Tokens(c).Text).SingleLine().Grow(1).Shrink(1).MinWidth(0)
	}
}
