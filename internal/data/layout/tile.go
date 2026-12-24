package layout

import "slices"

// A tab's panes can be tiled: laid out in columns of the same width, each
// split evenly among the panes in it. Panes of some kinds, as the assistant,
// are no part of the grid and stand in columns after it.

// Tile lays tab t out as a grid. The panes already in columns stay where they
// are; else they fill, in reading order, the columns that columns gives for
// their number. side tells the kinds left out of the grid.
func (w *Workspace) Tile(t *Tab, columns func(n int) int, side func(Kind) bool) {
	cols, sides := t.grid(columns, side)
	w.build(t, cols, sides)
}

// AddTile adds item to tab t, laid out as a grid (Tile): in a column of its
// own while there are fewer than columns gives, else at the end of the
// shortest one. An item of another pane leaves it. The new pane has the
// focus.
func (w *Workspace) AddTile(t *Tab, item Item, columns func(n int) int, side func(Kind) bool) {
	if from, p := w.Locate(item.ID); from == t && t.Root == p {
		return
	} else if from != nil {
		w.remove(from, p)
	}
	cols, sides := t.grid(columns, side)
	n := 1
	for _, col := range cols {
		n += len(col)
	}
	fresh := &Node{ID: w.id(), Item: item}
	if len(cols) < columns(n) || len(cols) == 0 {
		cols = append(cols, []*Node{fresh})
	} else {
		at := 0
		for i, col := range cols {
			if len(col) <= len(cols[at]) {
				at = i
			}
		}
		cols[at] = append(cols[at], fresh)
	}
	w.build(t, cols, sides)
	t.Focus = fresh.ID
}

// grid is tab t's panes by column, and those side leaves out of them.
func (t *Tab) grid(columns func(n int) int, side func(Kind) bool) (cols [][]*Node, sides []*Node) {
	var panes []*Node
	for _, p := range t.Panes() {
		if side(p.Item.Kind) {
			sides = append(sides, p)
		} else {
			panes = append(panes, p)
		}
	}
	if len(panes) == 0 {
		return nil, sides
	}
	cols, ok := columnsOf(t.Root, side)
	if ok {
		return cols, sides
	}
	// Not a grid: filled anew, the later columns with the odd panes.
	total := len(panes)
	k := min(max(columns(total), 1), total)
	cols = nil
	for i := range k {
		n := (total + i) / k
		cols, panes = append(cols, panes[:n:n]), panes[n:]
	}
	return cols, sides
}

// columnsOf are the columns node n is split into, if it is nothing but
// columns of panes, those of side aside.
func columnsOf(n *Node, side func(Kind) bool) ([][]*Node, bool) {
	if n.Leaf() {
		if side(n.Item.Kind) {
			return nil, true
		}
		return [][]*Node{{n}}, true
	}
	a, ok := columnsOf(n.A, side)
	b, ok2 := columnsOf(n.B, side)
	switch {
	case !ok || !ok2:
		return nil, false
	case n.Axis == Row || len(a) == 0 || len(b) == 0:
		return append(a, b...), true
	case len(a) == 1 && len(b) == 1:
		return [][]*Node{append(slices.Clone(a[0]), b[0]...)}, true
	}
	return nil, false // rows of columns
}

// build makes tab t's tree of the columns of a grid and the panes after it.
func (w *Workspace) build(t *Tab, cols [][]*Node, sides []*Node) {
	var columns []*Node
	for _, col := range cols {
		columns = append(columns, w.even(Column, col))
	}
	root := w.even(Row, columns)
	for _, s := range sides {
		if root == nil {
			root = s
			continue
		}
		root = &Node{ID: w.id(), Axis: Row, Ratio: 0.7, A: root, B: s}
	}
	t.Root, t.Tiled = root, true
}

// even splits the room evenly among nodes, along axis.
func (w *Workspace) even(axis Axis, nodes []*Node) *Node {
	switch len(nodes) {
	case 0:
		return nil
	case 1:
		return nodes[0]
	}
	return &Node{ID: w.id(), Axis: axis, Ratio: 1 / float32(len(nodes)), A: nodes[0], B: w.even(axis, nodes[1:])}
}
