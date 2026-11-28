package tree

import (
	"reflect"
	"strings"
	"testing"

	"github.com/egorparfenenko/cdiff/internal/source"
)

func makeWorktree(label string, paths ...string) *source.Worktree {
	wt := &source.Worktree{Spec: source.Spec{Label: label}}
	for _, p := range paths {
		f := &source.ChangedFile{Worktree: wt, Path: p, OldPath: p, Added: 1, Deleted: 2}
		if strings.HasPrefix(p, "gen/") {
			f.Noise = true
		}
		wt.Files = append(wt.Files, f)
	}
	return wt
}

func renderRows(rows []Row) []string {
	lines := make([]string, len(rows))
	for i, r := range rows {
		lines[i] = strings.Repeat("  ", r.Depth) + r.Node.Name
	}
	return lines
}

func TestBuild(t *testing.T) {
	t.Run("compresses single child directory chains", func(t *testing.T) {
		// Arrange
		wt := makeWorktree("api/main", "internal/handler/user.go", "internal/handler/auth.go")

		// Act
		roots := Build([]*source.Worktree{wt})

		// Assert
		got := renderRows(Flatten(roots, ""))
		want := []string{"api/main", "  internal/handler", "    auth.go", "    user.go"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("does not merge a directory into its only file", func(t *testing.T) {
		// Arrange
		wt := makeWorktree("r", "a/b/c.go")

		// Act
		roots := Build([]*source.Worktree{wt})

		// Assert
		got := renderRows(Flatten(roots, ""))
		want := []string{"r", "  a/b", "    c.go"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("puts directories before files in alphabetical order", func(t *testing.T) {
		// Arrange
		wt := makeWorktree("r", "z.go", "b/x.go", "a.go", "a/y.go")

		// Act
		roots := Build([]*source.Worktree{wt})

		// Assert
		got := renderRows(Flatten(roots, ""))
		want := []string{"r", "  a", "    y.go", "  b", "    x.go", "  a.go", "  z.go"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("sums stats of repo and directory rows", func(t *testing.T) {
		// Arrange
		wt := makeWorktree("r", "d/a.go", "d/b.go", "c.go")

		// Act
		roots := Build([]*source.Worktree{wt})

		// Assert
		repo, dir := roots[0], roots[0].Children[0]
		if repo.Added != 3 || repo.Deleted != 6 || dir.Added != 2 || dir.Deleted != 4 {
			t.Fatalf("got repo +%d -%d, dir +%d -%d", repo.Added, repo.Deleted, dir.Added, dir.Deleted)
		}
	})

	t.Run("groups noise files collapsed at the end", func(t *testing.T) {
		// Arrange
		wt := makeWorktree("r", "gen/a.pb.go", "main.go", "gen/b.pb.go")

		// Act
		roots := Build([]*source.Worktree{wt})

		// Assert
		children := roots[0].Children
		group := children[len(children)-1]
		if group.Kind != NodeGroup || group.Expanded || CountFiles(group) != 2 {
			t.Fatalf("got last child %+v, want a collapsed group of 2", group)
		}
		got := renderRows(Flatten(roots, ""))
		want := []string{"r", "  main.go", "  generated"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("keeps missing worktrees as empty repo rows in order", func(t *testing.T) {
		// Arrange
		gone := makeWorktree("gone")
		gone.Missing = true
		wts := []*source.Worktree{makeWorktree("a", "x.go"), gone, makeWorktree("b", "y.go")}

		// Act
		roots := Build(wts)

		// Assert
		if len(roots) != 3 || roots[1].Name != "gone" || len(roots[1].Children) != 0 {
			t.Fatalf("got %d roots, middle %q with %d children", len(roots), roots[1].Name, len(roots[1].Children))
		}
	})
}

func TestFlatten(t *testing.T) {
	t.Run("marks the last visible child on every level", func(t *testing.T) {
		// Arrange
		roots := Build([]*source.Worktree{makeWorktree("r", "d/a.go", "d/b.go", "c.go")})

		// Act
		rows := Flatten(roots, "")

		// Assert
		got := make([][]bool, len(rows))
		for i, r := range rows {
			got[i] = r.Lasts
		}
		want := [][]bool{nil, {false}, {false, false}, {false, true}, {true}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("computes last children among filtered rows", func(t *testing.T) {
		// Arrange
		roots := Build([]*source.Worktree{makeWorktree("r", "a.go", "b.go")})

		// Act
		rows := Flatten(roots, "a.go")

		// Assert
		if len(rows) != 2 || !rows[1].Lasts[0] {
			t.Fatalf("got %d rows, last=%v; want a.go as the last child", len(rows), rows[len(rows)-1].Lasts)
		}
	})

	t.Run("hides children of a collapsed directory", func(t *testing.T) {
		// Arrange
		roots := Build([]*source.Worktree{makeWorktree("r", "d/a.go", "b.go")})
		roots[0].Children[0].Expanded = false

		// Act
		rows := Flatten(roots, "")

		// Assert
		got := renderRows(rows)
		want := []string{"r", "  d", "  b.go"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("keeps matching files and expands their ancestors", func(t *testing.T) {
		// Arrange
		roots := Build([]*source.Worktree{makeWorktree("api", "d/User.go", "d/other.go", "x.go")})
		SetExpandedAll(roots, false)

		// Act
		rows := Flatten(roots, "user")

		// Assert
		got := renderRows(rows)
		want := []string{"api", "  d", "    User.go"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("matches against the worktree label", func(t *testing.T) {
		// Arrange
		roots := Build([]*source.Worktree{makeWorktree("api", "a.go"), makeWorktree("web", "b.go")})

		// Act
		rows := Flatten(roots, "WEB/")

		// Assert
		got := renderRows(rows)
		want := []string{"web", "  b.go"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("returns nothing when no file matches", func(t *testing.T) {
		// Arrange
		roots := Build([]*source.Worktree{makeWorktree("api", "a.go")})

		// Act
		rows := Flatten(roots, "zzz")

		// Assert
		if len(rows) != 0 {
			t.Fatalf("got %d rows, want 0", len(rows))
		}
	})
}

func TestViewed(t *testing.T) {
	t.Run("toggles a file on and off", func(t *testing.T) {
		// Arrange
		v := Viewed{}
		f := &source.ChangedFile{}

		// Act
		first, second := v.Toggle(f), v.Toggle(f)

		// Assert
		if !first || second || v[f] {
			t.Fatalf("got %v then %v", first, second)
		}
	})

	t.Run("marks a directory viewed only when all its files are", func(t *testing.T) {
		// Arrange
		roots := Build([]*source.Worktree{makeWorktree("r", "d/a.go", "d/b.go")})
		dir := roots[0].Children[0]
		v := Viewed{}
		v.Toggle(dir.Children[0].File)

		// Act
		partly := v.IsAllViewed(dir)
		v.Toggle(dir.Children[1].File)
		fully := v.IsAllViewed(dir)

		// Assert
		if partly || !fully {
			t.Fatalf("got partly=%v fully=%v", partly, fully)
		}
	})

	t.Run("finds the next unviewed file and wraps around", func(t *testing.T) {
		// Arrange
		files := ListFiles(Build([]*source.Worktree{makeWorktree("r", "a.go", "b.go", "c.go")}))
		v := Viewed{}
		v.Toggle(files[2].File)

		// Act
		got := v.FindNextUnviewed(files, files[1])

		// Assert
		if got != files[0] {
			t.Fatalf("got %v, want %s", got, files[0].Name)
		}
	})

	t.Run("returns nil when every file is viewed", func(t *testing.T) {
		// Arrange
		files := ListFiles(Build([]*source.Worktree{makeWorktree("r", "a.go")}))
		v := Viewed{}
		v.Toggle(files[0].File)

		// Act
		got := v.FindNextUnviewed(files, files[0])

		// Assert
		if got != nil {
			t.Fatalf("got %s, want nil", got.Name)
		}
	})
}

func TestGetStatus(t *testing.T) {
	buildRoot := func(statuses ...byte) *Node {
		wt := &source.Worktree{Spec: source.Spec{Label: "r"}}
		for i, st := range statuses {
			p := string(rune('a'+i)) + ".go"
			wt.Files = append(wt.Files, &source.ChangedFile{Worktree: wt, Path: p, OldPath: p, Status: st})
		}
		return Build([]*source.Worktree{wt})[0]
	}

	t.Run("returns A when every file was added", func(t *testing.T) {
		// Arrange
		root := buildRoot('A', 'A')

		// Act
		got := GetStatus(root)

		// Assert
		if got != 'A' {
			t.Fatalf("got %q, want A", got)
		}
	})

	t.Run("returns D when every file was deleted", func(t *testing.T) {
		// Arrange
		root := buildRoot('D', 'D')

		// Act
		got := GetStatus(root)

		// Assert
		if got != 'D' {
			t.Fatalf("got %q, want D", got)
		}
	})

	t.Run("returns M for mixed changes", func(t *testing.T) {
		// Arrange
		root := buildRoot('A', 'D')

		// Act
		got := GetStatus(root)

		// Assert
		if got != 'M' {
			t.Fatalf("got %q, want M", got)
		}
	})

	t.Run("returns M when a rename is inside", func(t *testing.T) {
		// Arrange
		root := buildRoot('A', 'R')

		// Act
		got := GetStatus(root)

		// Assert
		if got != 'M' {
			t.Fatalf("got %q, want M", got)
		}
	})

	t.Run("returns zero for an empty repo", func(t *testing.T) {
		// Arrange
		root := buildRoot()

		// Act
		got := GetStatus(root)

		// Assert
		if got != 0 {
			t.Fatalf("got %q, want 0", got)
		}
	})
}
