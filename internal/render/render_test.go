package render

import (
	"fmt"
	"testing"
)

func TestNewRenderer(t *testing.T) {
	t.Run("uses separators as hunk start for built-ins", func(t *testing.T) {
		// Arrange
		r, err := NewRenderer("difft", "", NewTempDir())
		if err != nil {
			t.Fatal(err)
		}

		// Act
		header := r.IsHunkStart("── 2/3 ─────")
		body := r.IsHunkStart("12 foo        12 foo")

		// Assert
		if !header || body {
			t.Fatalf("got header=%v body=%v", header, body)
		}
	})

	t.Run("uses at signs as hunk start for templates", func(t *testing.T) {
		// Arrange
		r, err := NewRenderer("stdin:delta --width {width}", "", NewTempDir())
		if err != nil {
			t.Fatal(err)
		}

		// Act
		got := r.IsHunkStart("@@ -1,2 +1,3 @@")

		// Assert
		if !got {
			t.Fatal("expected a hunk start")
		}
	})

	t.Run("matches a custom regex against raw built-in output", func(t *testing.T) {
		// Arrange
		r, err := NewRenderer("difft", difftHunkRegex, NewTempDir())
		if err != nil {
			t.Fatal(err)
		}

		// Act
		got := r.IsHunkStart("a.go --- 2/3 --- Go")

		// Assert
		if !got {
			t.Fatal("expected a hunk start")
		}
	})

	t.Run("uses a custom hunk regex", func(t *testing.T) {
		// Arrange
		r, err := NewRenderer("files:mydiff {old} {new}", "^HUNK", NewTempDir())
		if err != nil {
			t.Fatal(err)
		}

		// Act
		got := r.IsHunkStart("HUNK 1")

		// Assert
		if !got {
			t.Fatal("expected a hunk start")
		}
	})

	t.Run("rejects an unknown renderer", func(t *testing.T) {
		// Arrange
		spec := "meld"

		// Act
		_, err := NewRenderer(spec, "", NewTempDir())

		// Assert
		if err == nil {
			t.Fatal("expected an error")
		}
	})
}

func TestExpandTemplate(t *testing.T) {
	t.Run("quotes values that need it", func(t *testing.T) {
		// Arrange
		tmpl := "difft --width {width} {old} {new}"

		// Act
		got := expandTemplate(tmpl, map[string]string{"width": "80", "old": "/tmp/a b.go", "new": "/tmp/it's.go"})

		// Assert
		want := `difft --width 80 '/tmp/a b.go' '/tmp/it'\''s.go'`
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

func TestExpandTabs(t *testing.T) {
	t.Run("expands tabs to the next tab stop", func(t *testing.T) {
		// Arrange
		line := "a\tbc\td"

		// Act
		got := expandTabs(line)

		// Assert
		if got != "a   bc  d" {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("does not count escape sequences as columns", func(t *testing.T) {
		// Arrange
		line := "\x1b[32m+\x1b[m\tx"

		// Act
		got := expandTabs(line)

		// Assert
		if got != "\x1b[32m+\x1b[m   x" {
			t.Fatalf("got %q", got)
		}
	})
}

func TestTruncateLines(t *testing.T) {
	t.Run("cuts output with a notice", func(t *testing.T) {
		// Arrange
		lines := make([]string, MaxLines+5)

		// Act
		got := truncateLines(lines)

		// Assert
		if len(got) != MaxLines+1 || got[MaxLines] != fmt.Sprintf("… truncated (%d more lines)", 5) {
			t.Fatalf("got %d lines, last %q", len(got), got[len(got)-1])
		}
	})

	t.Run("keeps short output as is", func(t *testing.T) {
		// Arrange
		lines := []string{"a", "b"}

		// Act
		got := truncateLines(lines)

		// Assert
		if len(got) != 2 {
			t.Fatalf("got %d lines", len(got))
		}
	})
}
