package board

import (
	"strings"

	"github.com/yersonargotev/moonlink/internal/app"
)

// TreeRow is an issue in the Issues tab's tree, with its place in it.
type TreeRow struct {
	Item     app.Item
	Depth    int  // 0 for a root
	Up       int  // index in the rows of its parent, or -1 for a root
	Children bool // it has children in the tree
}

// IssueTree orders the items q selects as the Issues tab's tree: each issue
// nests under its parent issue when the parent is among them, at any depth,
// in a different repository or not; an issue whose parent is not among them
// is a root. Roots keep project order and children follow their parent in
// that order, every parent before its children. An issue that no root
// reaches (a cycle of parents, which GitHub does not allow) is shown as a
// root, so none disappears.
func (b Board) IssueTree(q Query) []TreeRow {
	items := b.Select(q)
	key := func(k interface{ Key() string }) string { return strings.ToLower(k.Key()) }
	index := make(map[string]int, len(items))
	for i, it := range items {
		index[key(it)] = i
	}
	children := map[int][]int{}
	var roots []int
	for i, it := range items {
		if p := it.Parent; p != nil {
			if j, ok := index[key(p)]; ok && j != i {
				children[j] = append(children[j], i)
				continue
			}
		}
		roots = append(roots, i)
	}
	out := make([]TreeRow, 0, len(items))
	seen := make([]bool, len(items))
	var walk func(i, depth, up int)
	walk = func(i, depth, up int) {
		seen[i] = true
		at := len(out)
		out = append(out, TreeRow{Item: items[i], Depth: depth, Up: up, Children: len(children[i]) > 0})
		for _, c := range children[i] {
			if !seen[c] {
				walk(c, depth+1, at)
			}
		}
	}
	for _, i := range roots {
		walk(i, 0, -1)
	}
	for i := range items {
		if !seen[i] {
			walk(i, 0, -1)
		}
	}
	return out
}
