package layout

import (
	"fmt"
	"strings"
	"testing"
)

func squares(n int) int {
	c := 1
	for c*c < n {
		c++
	}
	return c
}

func isAI(k Kind) bool { return k == AI }

// drawn writes a tree: panes by the ID of their item, columns with | and
// rows with /.
func drawn(n *Node) string {
	if n.Leaf() {
		return fmt.Sprint(n.Item.ID)
	}
	sep := "|"
	if n.Axis == Column {
		sep = "/"
	}
	return "(" + drawn(n.A) + sep + drawn(n.B) + ")"
}

func TestAddTile(t *testing.T) {
	w := New()
	tab := w.Open(Item{ID: 1})
	for i, want := range []string{"(1|2)", "(1|(2/3))", "((1/4)|(2/3))", "((1/4)|((2/3)|5))", "((1/4)|((2/3)|(5/6)))"} {
		id := i + 2
		w.AddTile(tab, Item{ID: id, Kind: Kind(id % 2)}, squares, isAI)
		if got := drawn(tab.Root); got != want {
			t.Fatalf("with %d: %s, want %s", id, got, want)
		}
		if tab.Focused().ID != id || !tab.Tiled {
			t.Fatalf("with %d: focused %d, tiled %v", id, tab.Focused().ID, tab.Tiled)
		}
	}
	if r := tab.Root.Ratio; r < 0.33 || r > 0.34 {
		t.Errorf("the first of three columns has %v", r)
	}
	seen := map[int]bool{}
	var walk func(n *Node)
	walk = func(n *Node) {
		if seen[n.ID] {
			t.Errorf("node %d twice", n.ID)
		}
		seen[n.ID] = true
		if !n.Leaf() {
			walk(n.A)
			walk(n.B)
		}
	}
	walk(tab.Root)
}

func TestTile(t *testing.T) {
	leaf := func(id int, k Kind) *Node { return &Node{ID: 100 + id, Item: Item{ID: id, Kind: k}} }
	split := func(x Axis, a, b *Node) *Node { return &Node{ID: a.ID*7 + b.ID*11, Axis: x, Ratio: 0.9, A: a, B: b} }
	for _, tc := range []struct {
		root *Node
		want string
	}{
		{leaf(1, 0), "1"},
		{split(Row, leaf(1, 0), leaf(2, Files)), "(1|2)"},
		{split(Column, leaf(1, 0), leaf(2, 0)), "(1/2)"}, // kept, one column
		{split(Row, split(Row, leaf(1, 0), leaf(9, AI)), leaf(2, 0)), "((1|2)|9)"},
		{split(Row, split(Column, leaf(1, 0), split(Row, leaf(2, 0), leaf(9, AI))), leaf(3, 0)), "(((1/2)|3)|9)"},
		// Rows of columns are no grid: laid out anew.
		{split(Column, split(Row, leaf(1, 0), leaf(2, 0)), leaf(3, 0)), "(1|(2/3))"},
		{split(Column, split(Row, leaf(1, 0), leaf(2, 0)), split(Row, leaf(3, 0), leaf(4, 0))), "((1/2)|(3/4))"},
		{split(Row, leaf(8, AI), leaf(9, AI)), "(8|9)"},
	} {
		w := New()
		w.AddTab(tc.root, tc.root.ID)
		tab := w.ActiveTab()
		before := drawn(tab.Root)
		w.Tile(tab, squares, isAI)
		if got := drawn(tab.Root); got != tc.want {
			t.Errorf("%s: %s, want %s", before, got, tc.want)
		}
		if strings.HasPrefix(tc.want, "(1") && tab.Root.Ratio != 0.5 {
			t.Errorf("%s: the first half has %v", before, tab.Root.Ratio)
		}
	}
}

// A pane of another tab, or of this one, moves into the grid.
func TestAddTileMoves(t *testing.T) {
	w := New()
	one, two := w.Open(Item{ID: 1}), w.Open(Item{ID: 2})
	w.AddTile(one, Item{ID: 2}, squares, isAI)
	if len(w.Tabs) != 1 || w.Tabs[0] != one || drawn(one.Root) != "(1|2)" {
		t.Fatalf("%d tabs, %s", len(w.Tabs), drawn(one.Root))
	}
	_ = two
	w.AddTile(one, Item{ID: 1}, squares, isAI)
	if got := drawn(one.Root); got != "(2|1)" {
		t.Fatalf("moved within: %s", got)
	}
	w.Close(1)
	w.AddTile(one, Item{ID: 2}, squares, isAI)
	if got := drawn(one.Root); got != "2" || len(w.Tabs) != 1 {
		t.Fatalf("onto itself: %s, %d tabs", got, len(w.Tabs))
	}
}
