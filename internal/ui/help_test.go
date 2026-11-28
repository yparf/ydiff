package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestHelp(t *testing.T) {
	t.Run("describes every bound action", func(t *testing.T) {
		// Arrange
		sections := buildHelpSections()

		// Act
		var missing []string
		for _, s := range sections {
			for _, e := range s.entries {
				if e.desc == "" {
					missing = append(missing, s.title+": "+e.keys)
				}
			}
		}

		// Assert
		if len(missing) > 0 {
			t.Fatalf("bindings without help: %v", missing)
		}
	})

	t.Run("joins sequences and aliases of one action", func(t *testing.T) {
		// Arrange
		sections := buildHelpSections()

		// Act
		var got string
		for _, e := range sections[1].entries {
			if e.desc == actionHelp[ActionCursorDown] {
				got = e.keys
			}
		}

		// Assert
		if got != "j / down" {
			t.Fatalf("got %q, want %q", got, "j / down")
		}
	})

	t.Run("opens on question mark and lists the bindings", func(t *testing.T) {
		// Arrange
		m := buildTestModel("a.go")
		m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})

		// Act
		typeRunes(m, "?")

		// Assert
		view := ansi.Strip(m.View())
		if !m.showHelp || !strings.Contains(view, "zM") || !strings.Contains(view, "collapse all") {
			t.Fatalf("got showHelp=%v, view:\n%s", m.showHelp, view)
		}
	})

	t.Run("ignores other keys while open", func(t *testing.T) {
		// Arrange
		m := buildTestModel("a.go", "b.go")
		typeRunes(m, "?")
		before := m.cursor

		// Act
		typeRunes(m, "nv")

		// Assert
		if !m.showHelp || m.cursor != before || m.countViewed() != 0 {
			t.Fatalf("got showHelp=%v cursor=%d viewed=%d", m.showHelp, m.cursor, m.countViewed())
		}
	})

	t.Run("closes on escape and q", func(t *testing.T) {
		for _, key := range []tea.KeyMsg{{Type: tea.KeyEsc}, {Type: tea.KeyRunes, Runes: []rune("q")}} {
			// Arrange
			m := buildTestModel("a.go")
			typeRunes(m, "?")

			// Act
			_, cmd := m.Update(key)

			// Assert
			if m.showHelp || cmd != nil {
				t.Fatalf("%s: got showHelp=%v, quit cmd=%v", key, m.showHelp, cmd != nil)
			}
		}
	})
}
