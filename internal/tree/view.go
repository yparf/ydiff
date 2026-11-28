package tree

import (
	"strings"

	"github.com/egorparfenenko/cdiff/internal/source"
)

// Row is one visible sidebar row.
type Row struct {
	Node  *Node
	Depth int
	// Lasts has one entry per level below the repo: Lasts[i] reports whether
	// the node on the path at depth i+1 is the last visible child of its
	// parent. The final entry is the row itself. It drives the tree guides.
	Lasts []bool
}

// Flatten returns the visible rows. With a non-empty filter only files
// whose label/path contains it (case-insensitive) and their ancestors are
// kept, and those ancestors are shown expanded.
func Flatten(roots []*Node, filter string) []Row {
	filter = strings.ToLower(filter)
	var rows []Row
	var walk func(n *Node, lasts []bool)
	walk = func(n *Node, lasts []bool) {
		rows = append(rows, Row{Node: n, Depth: len(lasts), Lasts: lasts})
		if !n.Expanded && filter == "" {
			return
		}
		var visible []*Node
		for _, c := range n.Children {
			if filter == "" || hasMatch(c, filter) {
				visible = append(visible, c)
			}
		}
		for i, c := range visible {
			childLasts := append(append([]bool(nil), lasts...), i == len(visible)-1)
			walk(c, childLasts)
		}
	}
	for _, r := range roots {
		if filter == "" || hasMatch(r, filter) {
			walk(r, nil)
		}
	}
	return rows
}

// IsMatch reports whether file node n matches the filter.
func IsMatch(n *Node, filter string) bool {
	if filter == "" {
		return true
	}
	return n.File != nil && strings.Contains(strings.ToLower(n.File.GetDisplayPath()), strings.ToLower(filter))
}

func hasMatch(n *Node, lowerFilter string) bool {
	if n.Kind == NodeFile {
		return IsMatch(n, lowerFilter)
	}
	for _, c := range n.Children {
		if hasMatch(c, lowerFilter) {
			return true
		}
	}
	return false
}

// Viewed is the set of files marked as viewed. It lives only in memory.
type Viewed map[*source.ChangedFile]bool

// Toggle flips the mark of f and returns the new state.
func (v Viewed) Toggle(f *source.ChangedFile) bool {
	if v[f] {
		delete(v, f)
		return false
	}
	v[f] = true
	return true
}

// IsAllViewed reports whether every file under n is viewed. A node with no
// files is not viewed.
func (v Viewed) IsAllViewed(n *Node) bool {
	if n.Kind == NodeFile {
		return v[n.File]
	}
	if len(n.Children) == 0 {
		return false
	}
	for _, c := range n.Children {
		if !v.IsAllViewed(c) {
			return false
		}
	}
	return true
}

// FindNextUnviewed returns the first unviewed file after from in files,
// wrapping around. It returns nil when every file is viewed.
func (v Viewed) FindNextUnviewed(files []*Node, from *Node) *Node {
	start := -1
	for i, f := range files {
		if f == from {
			start = i
			break
		}
	}
	for step := 1; step <= len(files); step++ {
		f := files[(start+step+len(files))%len(files)]
		if !v[f.File] {
			return f
		}
	}
	return nil
}
