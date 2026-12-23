package app

import (
	"panessh/internal/data/assets"
)

// hostsView keeps what hostsBy found for a store, at its Rev, and a
// query, so that a frame does not sort and group every host again.
type hostsView struct {
	st      *assets.Store
	rev     uint64
	query   string
	favs    []assets.Host
	groups  []string
	byGroup map[string][]assets.Host
}

// get is hostsBy(st, query), found again only once either changed. The
// slices are shared from frame to frame: callers must not change them.
func (v *hostsView) get(st *assets.Store, query string) (favorites []assets.Host, groups []string, byGroup map[string][]assets.Host) {
	// Rev is read first: a change while hostsBy reads is found again
	// next time.
	if rev := st.Rev(); v.byGroup == nil || v.st != st || v.rev != rev || v.query != query {
		v.favs, v.groups, v.byGroup = hostsBy(st, query)
		v.st, v.rev, v.query = st, rev, query
	}
	return v.favs, v.groups, v.byGroup
}

// hostsBy groups the hosts the sidebar shows, filtered by the search.
func hostsBy(st *assets.Store, query string) (favorites []assets.Host, groups []string, byGroup map[string][]assets.Host) {
	hosts := st.List()
	if query != "" {
		hosts = st.Search(query)
	}
	byGroup = map[string][]assets.Host{}
	for _, h := range hosts {
		if h.Favorite {
			favorites = append(favorites, h)
		}
		byGroup[h.Group] = append(byGroup[h.Group], h)
	}
	// Groups made on their own show while empty, but not in a search,
	// where a group shows for the hosts of its subgroups too.
	found := map[string]bool{}
	for g := range byGroup {
		for ; g != "" && !found[g]; g = assets.GroupParent(g) {
			found[g] = true
		}
	}
	for _, g := range st.Groups() {
		if found[g] || query == "" {
			groups = append(groups, g)
		}
	}
	return
}
