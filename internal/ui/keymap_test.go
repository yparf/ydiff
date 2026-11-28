package ui

import "testing"

func resolveSequence(focus Focus, keys ...string) []Action {
	var actions []Action
	pending := ""
	for _, k := range keys {
		var a Action
		a, pending = ResolveKey(focus, pending, k)
		actions = append(actions, a)
	}
	return actions
}

func TestResolveKey(t *testing.T) {
	t.Run("waits for the second g and then goes to the first row", func(t *testing.T) {
		// Arrange
		keys := []string{"g", "g"}

		// Act
		got := resolveSequence(FocusSidebar, keys...)

		// Assert
		if got[0] != ActionNone || got[1] != ActionCursorFirst {
			t.Fatalf("got %v", got)
		}
	})

	t.Run("maps gg to scroll top in the diff pane", func(t *testing.T) {
		// Arrange
		keys := []string{"g", "g"}

		// Act
		got := resolveSequence(FocusDiff, keys...)

		// Assert
		if got[1] != ActionScrollTop {
			t.Fatalf("got %v", got)
		}
	})

	t.Run("jumps to the next hunk on bracket c in any pane", func(t *testing.T) {
		for _, focus := range []Focus{FocusSidebar, FocusDiff} {
			// Arrange
			keys := []string{"]", "c"}

			// Act
			got := resolveSequence(focus, keys...)

			// Assert
			if got[0] != ActionNone || got[1] != ActionNextHunk {
				t.Fatalf("focus %v: got %v", focus, got)
			}
		}
	})

	t.Run("maps n and N to the next hunk and the next file", func(t *testing.T) {
		for _, focus := range []Focus{FocusSidebar, FocusDiff} {
			// Arrange
			keys := []string{"n", "N"}

			// Act
			got := resolveSequence(focus, keys...)

			// Assert
			if got[0] != ActionNextHunk || got[1] != ActionNextFile {
				t.Fatalf("focus %v: got %v", focus, got)
			}
		}
	})

	t.Run("collapses all on zM", func(t *testing.T) {
		// Arrange
		keys := []string{"z", "M"}

		// Act
		got := resolveSequence(FocusSidebar, keys...)

		// Assert
		if got[1] != ActionFoldCloseAll {
			t.Fatalf("got %v", got)
		}
	})

	t.Run("runs the key alone after a broken sequence", func(t *testing.T) {
		// Arrange
		keys := []string{"z", "j"}

		// Act
		got := resolveSequence(FocusSidebar, keys...)

		// Assert
		if got[1] != ActionCursorDown {
			t.Fatalf("got %v", got)
		}
	})

	t.Run("starts a new prefix after a broken one", func(t *testing.T) {
		// Arrange
		keys := []string{"z", "g", "g"}

		// Act
		got := resolveSequence(FocusSidebar, keys...)

		// Assert
		if got[2] != ActionCursorFirst {
			t.Fatalf("got %v", got)
		}
	})

	t.Run("does not treat c as a prefix of ctrl+c", func(t *testing.T) {
		// Arrange
		pending := ""

		// Act
		_, gotPending := ResolveKey(FocusSidebar, pending, "c")

		// Assert
		if gotPending != "" {
			t.Fatalf("got pending %q", gotPending)
		}
	})

	t.Run("ignores z folds in the diff pane", func(t *testing.T) {
		// Arrange
		keys := []string{"z", "M"}

		// Act
		got := resolveSequence(FocusDiff, keys...)

		// Assert
		if got[0] != ActionNone || got[1] != ActionNone {
			t.Fatalf("got %v", got)
		}
	})
}

func TestParseFirstHunkLine(t *testing.T) {
	t.Run("reads the new start line of the first hunk", func(t *testing.T) {
		// Arrange
		diff := "diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -10,2 +12,3 @@ func\n-a\n+b\n@@ -40 +41 @@\n"

		// Act
		got := parseFirstHunkLine(diff)

		// Assert
		if got != 12 {
			t.Fatalf("got %d, want 12", got)
		}
	})

	t.Run("uses line one when lines were only deleted at the top", func(t *testing.T) {
		// Arrange
		diff := "@@ -1,2 +0,0 @@\n-a\n-b\n"

		// Act
		got := parseFirstHunkLine(diff)

		// Assert
		if got != 1 {
			t.Fatalf("got %d, want 1", got)
		}
	})

	t.Run("uses line one without hunks", func(t *testing.T) {
		// Arrange
		diff := ""

		// Act
		got := parseFirstHunkLine(diff)

		// Assert
		if got != 1 {
			t.Fatalf("got %d, want 1", got)
		}
	})
}
