package render

import (
	"reflect"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func stripLines(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = ansi.Strip(l)
	}
	return out
}

func TestRewriteGitHeaders(t *testing.T) {
	t.Run("drops file headers and turns hunks into separators", func(t *testing.T) {
		// Arrange
		lines := []string{
			"\x1b[1mdiff --git a/x.go b/x.go\x1b[m",
			"\x1b[1mindex 1..2 100644\x1b[m",
			"\x1b[1m--- a/x.go\x1b[m",
			"\x1b[1m+++ b/x.go\x1b[m",
			"\x1b[36m@@ -10,2 +12,3 @@\x1b[m func Foo() {",
			" a",
			"+b",
			"\x1b[36m@@ -40 +41 @@\x1b[m",
			"-c",
		}

		// Act
		got := stripLines(rewriteGitHeaders(lines, 30))

		// Assert
		want := []string{
			"── line 12 · func Foo() { ────",
			" a",
			"+b",
			"── line 41 ───────────────────",
			"-c",
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("drops rename headers", func(t *testing.T) {
		// Arrange
		lines := []string{
			"diff --git a/old.go b/new.go",
			"similarity index 90%",
			"rename from old.go",
			"rename to new.go",
			"@@ -1 +1 @@",
			"-a",
		}

		// Act
		got := stripLines(rewriteGitHeaders(lines, 14))

		// Assert
		want := []string{"── line 1 ────", "-a"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("keeps content lines that look like headers", func(t *testing.T) {
		// Arrange
		lines := []string{"@@ -1 +1 @@", "--- a/doc.md", "+++ b"}

		// Act
		got := stripLines(rewriteGitHeaders(lines, 14))

		// Assert
		want := []string{"── line 1 ────", "--- a/doc.md", "+++ b"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

func TestRewriteDifftHeaders(t *testing.T) {
	t.Run("turns numbered headers into separators", func(t *testing.T) {
		// Arrange
		lines := []string{"\x1b[1ma.go\x1b[0m --- 1/2 --- Go", "1 a  1 b", "", "a.go --- 2/2 --- Go", "9 c  9 d"}

		// Act
		got := stripLines(rewriteDifftHeaders(lines, 10))

		// Assert
		want := []string{"── 1/2 ───", "1 a  1 b", "", "── 2/2 ───", "9 c  9 d"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("drops a single hunk header", func(t *testing.T) {
		// Arrange
		lines := []string{"a.go --- Go", "1 package a"}

		// Act
		got := stripLines(rewriteDifftHeaders(lines, 10))

		// Assert
		want := []string{"1 package a"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("keeps parse error notes", func(t *testing.T) {
		// Arrange
		lines := []string{"a.go --- 1/2 --- Text (3 Go parse errors, exceeded DFT_PARSE_ERROR_LIMIT, first at 1:1)", "x"}

		// Act
		got := stripLines(rewriteDifftHeaders(lines, 10))

		// Assert
		want := []string{"── 1/2 · Text (3 Go parse errors) ──", "x"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}
