package ui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/yparf/ycompare/internal/source"
)

var hunkHeaderRe = regexp.MustCompile(`(?m)^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

func (m *Model) openEditor() tea.Cmd {
	n := m.getCurrentFile()
	if n == nil {
		return nil
	}
	f := n.File
	if f.Status == 'D' {
		m.notice = "file deleted"
		return nil
	}
	line := findFirstChangedLine(context.Background(), f)
	editor := strings.Fields(os.Getenv("EDITOR"))
	if len(editor) == 0 {
		editor = []string{"nvim"}
	}
	args := append(editor[1:], "+"+strconv.Itoa(line), filepath.Join(f.Worktree.Dir, f.Path))
	cmd := exec.Command(editor[0], args...)
	cmd.Dir = f.Worktree.Dir
	return tea.ExecProcess(cmd, func(err error) tea.Msg { return editorDoneMsg{err: err} })
}

// findFirstChangedLine returns the first changed line of the new file from
// the first hunk header of `git diff -U0`. It falls back to line 1.
func findFirstChangedLine(ctx context.Context, f *source.ChangedFile) int {
	if f.Status == 'A' {
		return 1
	}
	args := []string{"diff", "-U0", "--no-color", "-M", f.Worktree.Before, f.Worktree.After, "--", f.OldPath}
	if f.Path != f.OldPath {
		args = append(args, f.Path)
	}
	out, err := source.RunGit(ctx, f.Worktree.Dir, nil, args...)
	if err != nil {
		return 1
	}
	return parseFirstHunkLine(string(out))
}

func parseFirstHunkLine(diff string) int {
	match := hunkHeaderRe.FindStringSubmatch(diff)
	if match == nil {
		return 1
	}
	line, err := strconv.Atoi(match[1])
	if err != nil || line < 1 {
		return 1
	}
	return line
}
