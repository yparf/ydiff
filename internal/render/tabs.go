package render

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const tabWidth = 4

// expandTabs replaces tabs with spaces up to the next tab stop, skipping
// ANSI escape sequences when counting columns.
func expandTabs(line string) string {
	if !strings.Contains(line, "\t") {
		return line
	}
	var b strings.Builder
	col := 0
	for i := 0; i < len(line); {
		if line[i] == '\x1b' {
			end := findEscapeEnd(line, i)
			b.WriteString(line[i:end])
			i = end
			continue
		}
		if line[i] == '\t' {
			n := tabWidth - col%tabWidth
			b.WriteString(strings.Repeat(" ", n))
			col += n
			i++
			continue
		}
		j := i + 1
		for j < len(line) && line[j] != '\t' && line[j] != '\x1b' {
			j++
		}
		chunk := line[i:j]
		b.WriteString(chunk)
		col += ansi.StringWidth(chunk)
		i = j
	}
	return b.String()
}

// findEscapeEnd returns the index after the escape sequence that starts at i.
// It handles CSI (ESC [ ... final) and OSC (ESC ] ... BEL or ST) sequences;
// any other escape is treated as two bytes long.
func findEscapeEnd(s string, i int) int {
	if i+1 >= len(s) {
		return len(s)
	}
	switch s[i+1] {
	case '[':
		for j := i + 2; j < len(s); j++ {
			if s[j] >= 0x40 && s[j] <= 0x7e {
				return j + 1
			}
		}
		return len(s)
	case ']':
		for j := i + 2; j < len(s); j++ {
			if s[j] == '\a' {
				return j + 1
			}
			if s[j] == '\x1b' && j+1 < len(s) && s[j+1] == '\\' {
				return j + 2
			}
		}
		return len(s)
	}
	return i + 2
}
