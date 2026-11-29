package ui

import (
	"context"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/yparf/ycompare/internal/render"
	"github.com/yparf/ycompare/internal/source"
	"github.com/yparf/ycompare/internal/tree"
)

type stubRenderer struct{}

func (stubRenderer) Render(context.Context, *source.ChangedFile, render.RenderOpts) ([]string, error) {
	return []string{"@@ one", "a", "@@ two", "b"}, nil
}

func (stubRenderer) IsHunkStart(plainLine string) bool {
	return len(plainLine) >= 2 && plainLine[:2] == "@@"
}

func buildTestModel(paths ...string) *Model {
	wt := &source.Worktree{Spec: source.Spec{Label: "r"}}
	for _, p := range paths {
		wt.Files = append(wt.Files, &source.ChangedFile{Worktree: wt, Path: p, OldPath: p, Status: 'M'})
	}
	m := NewModel([]*source.Worktree{wt}, render.NewService(stubRenderer{}), false)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 10})
	return m
}

func typeRunes(m *Model, s string) {
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)})
}

func TestModel(t *testing.T) {
	t.Run("resolves runes that arrive in one message", func(t *testing.T) {
		// Arrange
		m := buildTestModel("d/a.go", "d/b.go")

		// Act
		typeRunes(m, "zM")

		// Assert
		if len(m.rows) != 1 || m.rows[0].Node.Kind != tree.NodeRepo {
			t.Fatalf("got %d rows, want only the collapsed repo", len(m.rows))
		}
	})

	t.Run("expands collapsed directories when jumping to the next file", func(t *testing.T) {
		// Arrange
		m := buildTestModel("a/x.go", "b/y.go")
		typeRunes(m, "zM")

		// Act
		typeRunes(m, "N")

		// Assert
		n := m.getCursorNode()
		// x.go is still shown in the diff pane, so the next file is y.go.
		if n == nil || n.Name != "y.go" || !n.Parent.Expanded {
			t.Fatalf("got cursor on %v, want y.go in an expanded dir", n)
		}
	})

	t.Run("marks a file viewed and moves to the next unviewed one", func(t *testing.T) {
		// Arrange
		m := buildTestModel("a.go", "b.go")

		// Act
		typeRunes(m, "v")

		// Assert
		if m.countViewed() != 1 || m.getCursorNode().Name != "b.go" {
			t.Fatalf("got viewed %d, cursor %s", m.countViewed(), m.getCursorNode().Name)
		}
	})

	t.Run("toggles a directory on enter", func(t *testing.T) {
		// Arrange
		m := buildTestModel("d/a.go", "d/b.go")
		m.cursor = 1
		dir := m.getCursorNode()

		// Act
		m.Update(tea.KeyMsg{Type: tea.KeyEnter})
		collapsed := !dir.Expanded
		m.Update(tea.KeyMsg{Type: tea.KeyEnter})

		// Assert
		if dir.Kind != tree.NodeDir || !collapsed || !dir.Expanded {
			t.Fatalf("got kind %v, collapsed %v, expanded again %v", dir.Kind, collapsed, dir.Expanded)
		}
	})

	t.Run("focuses the diff pane on enter on a file", func(t *testing.T) {
		// Arrange
		m := buildTestModel("a.go")
		m.cursor = 1

		// Act
		m.Update(tea.KeyMsg{Type: tea.KeyEnter})

		// Assert
		if m.focus != FocusDiff {
			t.Fatalf("got focus %v, want diff pane", m.focus)
		}
	})

	t.Run("hides the sidebar on enter in the diff pane", func(t *testing.T) {
		// Arrange
		m := buildTestModel("a.go")
		m.Update(tea.KeyMsg{Type: tea.KeyTab})

		// Act
		m.Update(tea.KeyMsg{Type: tea.KeyEnter})

		// Assert
		if !m.fullDiff || m.getDiffWidth() != 100 || m.diff.key.Width != 100 {
			t.Fatalf("got fullDiff=%v width=%d render width=%d", m.fullDiff, m.getDiffWidth(), m.diff.key.Width)
		}
	})

	t.Run("shows the hidden sidebar again on tab", func(t *testing.T) {
		// Arrange
		m := buildTestModel("a.go")
		m.Update(tea.KeyMsg{Type: tea.KeyTab})
		m.Update(tea.KeyMsg{Type: tea.KeyEnter})

		// Act
		m.Update(tea.KeyMsg{Type: tea.KeyTab})

		// Assert
		if m.fullDiff || m.focus != FocusSidebar || m.diff.key.Width == 100 {
			t.Fatalf("got fullDiff=%v focus=%v render width=%d", m.fullDiff, m.focus, m.diff.key.Width)
		}
	})

	t.Run("keeps typed text in the filter prompt", func(t *testing.T) {
		// Arrange
		m := buildTestModel("api.go", "web.go")

		// Act
		typeRunes(m, "/we")
		m.Update(tea.KeyMsg{Type: tea.KeyEnter})

		// Assert
		if m.filtering || m.filter != "we" || len(m.listFiles()) != 1 {
			t.Fatalf("got filtering=%v filter=%q files=%d", m.filtering, m.filter, len(m.listFiles()))
		}
	})

	t.Run("clears the filter on escape", func(t *testing.T) {
		// Arrange
		m := buildTestModel("api.go", "web.go")
		typeRunes(m, "/we")

		// Act
		m.Update(tea.KeyMsg{Type: tea.KeyEsc})

		// Assert
		if m.filtering || m.filter != "" || len(m.rows) != 3 {
			t.Fatalf("got filtering=%v filter=%q rows=%d", m.filtering, m.filter, len(m.rows))
		}
	})

	t.Run("puts a blank line before every repo", func(t *testing.T) {
		// Arrange
		a := &source.Worktree{Spec: source.Spec{Label: "a"}}
		a.Files = []*source.ChangedFile{{Worktree: a, Path: "x.go", OldPath: "x.go", Status: 'M'}}
		b := &source.Worktree{Spec: source.Spec{Label: "b"}}
		b.Files = []*source.ChangedFile{{Worktree: b, Path: "y.go", OldPath: "y.go", Status: 'M'}}
		m := NewModel([]*source.Worktree{a, b}, render.NewService(stubRenderer{}), false)

		// Act
		got := m.buildSidebarLines()

		// Assert
		want := []int{-1, 0, 1, -1, 2, 3}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})

	t.Run("shows the error of a missing worktree in the diff pane", func(t *testing.T) {
		// Arrange
		gone := &source.Worktree{Spec: source.Spec{Label: "gone", Dir: "/nope"}, Missing: true}
		m := NewModel([]*source.Worktree{gone}, render.NewService(stubRenderer{}), false)
		m.Update(tea.WindowSizeMsg{Width: 100, Height: 10})

		// Act
		view := ansi.Strip(m.View())

		// Assert
		if m.brokenRepo == nil || !strings.Contains(view, "worktree not found: /nope") {
			t.Fatalf("got brokenRepo=%v, view:\n%s", m.brokenRepo, view)
		}
	})

	t.Run("jumps to the next hunk", func(t *testing.T) {
		// Arrange
		m := buildTestModel("a.go")
		m.Update(tea.WindowSizeMsg{Width: 100, Height: 4})
		m.Update(renderedMsg{key: m.diff.key, lines: []string{"@@ one", "a", "b", "c", "@@ two", "d", "e", "f"}})

		// Act
		typeRunes(m, "]c")

		// Assert
		if m.diff.y != 4 {
			t.Fatalf("got y=%d, want 4", m.diff.y)
		}
	})

	t.Run("puts the last hunk at the top even near the end", func(t *testing.T) {
		// Arrange
		m := buildTestModel("a.go")
		m.Update(tea.WindowSizeMsg{Width: 100, Height: 6})
		m.Update(renderedMsg{key: m.diff.key, lines: []string{"@@ one", "a", "b", "c", "@@ two", "d"}})

		// Act
		typeRunes(m, "n")
		m.Update(tea.KeyMsg{Type: tea.KeyCtrlE})
		afterDown := m.diff.y
		m.Update(tea.KeyMsg{Type: tea.KeyCtrlY})

		// Assert
		if afterDown != 4 || m.diff.y != 3 {
			t.Fatalf("got y=%d and %d, want 4 and 3 after ctrl+e and ctrl+y", afterDown, m.diff.y)
		}
	})
}
