package render

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Built-in renderers replace their file and hunk headers with a dim
// separator line. The main pane header already shows path, kind and stats.
const (
	separatorPrefix = "── "
	separatorRegex  = `^── `
	dimSGR          = "\x1b[2m"
	resetSGR        = "\x1b[m"
)

var (
	gitHunkHeaderRe   = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@ ?(.*)$`)
	difftHunkHeaderRe = regexp.MustCompile(`^.+ --- (\d+/\d+) --- (.+)$`)
	difftFileHeaderRe = regexp.MustCompile(`^.+ --- (.+)$`)
)

// buildSeparator returns a dim "── label ────" line filled to width.
func buildSeparator(label string, width int) string {
	head := separatorPrefix + label + " "
	fill := max(2, width-ansi.StringWidth(head))
	return dimSGR + head + strings.Repeat("─", fill) + resetSGR
}

// rewriteGitHeaders drops the file header lines before the first hunk and
// turns each "@@ -a,b +c,d @@ context" line into a separator.
func rewriteGitHeaders(lines []string, width int) []string {
	out := make([]string, 0, len(lines))
	inHeader := true
	for _, line := range lines {
		plain := ansi.Strip(line)
		if strings.HasPrefix(plain, "diff --git ") {
			inHeader = true
			continue
		}
		m := gitHunkHeaderRe.FindStringSubmatch(plain)
		if m == nil {
			if !inHeader {
				out = append(out, line)
			}
			continue
		}
		inHeader = false
		label := "line " + m[1]
		if m[1] == "0" {
			label = "line 1"
		}
		if ctx := strings.TrimSpace(m[2]); ctx != "" {
			label += " · " + ctx
		}
		out = append(out, buildSeparator(label, width))
	}
	return out
}

// rewriteDifftHeaders turns "path --- 1/2 --- Lang" headers into separators.
// The language is kept only when it carries a note, such as parse errors.
// A single-hunk header on the first line is dropped unless it has a note.
func rewriteDifftHeaders(lines []string, width int) []string {
	out := make([]string, 0, len(lines))
	for i, line := range lines {
		plain := ansi.Strip(line)
		if m := difftHunkHeaderRe.FindStringSubmatch(plain); m != nil {
			label := m[1]
			if note := extractDifftNote(m[2]); note != "" {
				label += " · " + note
			}
			out = append(out, buildSeparator(label, width))
			continue
		}
		if i == 0 {
			if m := difftFileHeaderRe.FindStringSubmatch(plain); m != nil {
				if note := extractDifftNote(m[1]); note != "" {
					out = append(out, buildSeparator(note, width))
				}
				continue
			}
		}
		out = append(out, line)
	}
	return out
}

// extractDifftNote returns the language part of a difft header when it is
// more than a plain language name, cut to its first clause:
// "Text (3 Go parse errors, exceeded …)" becomes "Text (3 Go parse errors)".
func extractDifftNote(lang string) string {
	if !strings.Contains(lang, "(") {
		return ""
	}
	if head, _, ok := strings.Cut(lang, ", "); ok {
		return head + ")"
	}
	return lang
}
