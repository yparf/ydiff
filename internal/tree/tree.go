// Package tree builds the sidebar tree of changed files and keeps its
// expanded, filter and viewed state.
package tree

import (
	"sort"
	"strings"

	"github.com/egorparfenenko/cdiff/internal/source"
)

// NodeKind is the kind of a sidebar node.
type NodeKind int

const (
	NodeRepo NodeKind = iota
	NodeDir
	NodeGroup
	NodeFile
)

// Node is one row of the sidebar tree.
type Node struct {
	Kind     NodeKind
	Name     string
	Parent   *Node
	Children []*Node
	Expanded bool
	// Noise is set for the generated group and everything inside it.
	Noise    bool
	Added    int
	Deleted  int
	Worktree *source.Worktree
	File     *source.ChangedFile
}

// IsContainer reports whether the node can be expanded.
func (n *Node) IsContainer() bool {
	return n.Kind != NodeFile
}

// Build makes one repo node per worktree, in argument order. Missing
// worktrees get an empty repo node. Directory chains with a single child are compressed into one node, and
// noise files go into a collapsed group at the end of their worktree.
func Build(worktrees []*source.Worktree) []*Node {
	var roots []*Node
	for _, wt := range worktrees {
		if wt.Missing {
			roots = append(roots, &Node{Kind: NodeRepo, Name: wt.Label, Worktree: wt})
			continue
		}
		roots = append(roots, buildRepo(wt))
	}
	return roots
}

func buildRepo(wt *source.Worktree) *Node {
	repo := &Node{Kind: NodeRepo, Name: wt.Label, Worktree: wt, Expanded: true}
	group := &Node{Kind: NodeGroup, Name: "~ generated", Noise: true, Worktree: wt}
	for _, f := range wt.Files {
		parent := repo
		if f.Noise {
			parent = group
		}
		insertFile(parent, f)
	}
	for _, child := range repo.Children {
		compressNode(child)
	}
	for _, child := range group.Children {
		compressNode(child)
	}
	sortNode(repo)
	sortNode(group)
	if len(group.Children) > 0 {
		group.Parent = repo
		repo.Children = append(repo.Children, group)
	}
	sumStats(repo)
	return repo
}

func insertFile(root *Node, f *source.ChangedFile) {
	parts := strings.Split(f.Path, "/")
	parent := root
	for _, dir := range parts[:len(parts)-1] {
		parent = getOrAddDir(parent, dir)
	}
	parent.Children = append(parent.Children, &Node{
		Kind:     NodeFile,
		Name:     parts[len(parts)-1],
		Parent:   parent,
		Noise:    root.Noise,
		Worktree: root.Worktree,
		File:     f,
	})
}

func getOrAddDir(parent *Node, name string) *Node {
	for _, c := range parent.Children {
		if c.Kind == NodeDir && c.Name == name {
			return c
		}
	}
	dir := &Node{Kind: NodeDir, Name: name, Parent: parent, Expanded: true, Noise: parent.Noise, Worktree: parent.Worktree}
	parent.Children = append(parent.Children, dir)
	return dir
}

func compressNode(n *Node) {
	if n.Kind != NodeDir {
		return
	}
	for len(n.Children) == 1 && n.Children[0].Kind == NodeDir {
		only := n.Children[0]
		n.Name += "/" + only.Name
		n.Children = only.Children
		for _, c := range n.Children {
			c.Parent = n
		}
	}
	for _, c := range n.Children {
		compressNode(c)
	}
}

func sortNode(n *Node) {
	sort.SliceStable(n.Children, func(i, j int) bool {
		a, b := n.Children[i], n.Children[j]
		if (a.Kind == NodeDir) != (b.Kind == NodeDir) {
			return a.Kind == NodeDir
		}
		return a.Name < b.Name
	})
	for _, c := range n.Children {
		sortNode(c)
	}
}

func sumStats(n *Node) {
	if n.File != nil {
		n.Added, n.Deleted = n.File.Added, n.File.Deleted
		return
	}
	n.Added, n.Deleted = 0, 0
	for _, c := range n.Children {
		sumStats(c)
		n.Added += c.Added
		n.Deleted += c.Deleted
	}
}

// CountFiles returns the number of file nodes under n.
func CountFiles(n *Node) int {
	if n.Kind == NodeFile {
		return 1
	}
	count := 0
	for _, c := range n.Children {
		count += CountFiles(c)
	}
	return count
}

// ListFiles returns all file nodes in display order, ignoring collapse state.
func ListFiles(roots []*Node) []*Node {
	var files []*Node
	var walk func(*Node)
	walk = func(n *Node) {
		if n.Kind == NodeFile {
			files = append(files, n)
			return
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	return files
}

// ExpandAncestors expands every container above n.
func ExpandAncestors(n *Node) {
	for p := n.Parent; p != nil; p = p.Parent {
		p.Expanded = true
	}
}

// SetExpandedAll expands or collapses every container under roots.
func SetExpandedAll(roots []*Node, expanded bool) {
	var walk func(*Node)
	walk = func(n *Node) {
		if n.IsContainer() {
			n.Expanded = expanded
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, r := range roots {
		walk(r)
	}
}

// GetStatus returns the status letter of n. A file has its git status. A
// container is 'A' when every file inside was added, 'D' when every file
// was deleted and 'M' otherwise. A container without files returns 0.
func GetStatus(n *Node) byte {
	if n.File != nil {
		return n.File.Status
	}
	var status byte
	for _, f := range ListFiles([]*Node{n}) {
		s := f.File.Status
		if s != 'A' && s != 'D' {
			return 'M'
		}
		if status != 0 && status != s {
			return 'M'
		}
		status = s
	}
	return status
}
