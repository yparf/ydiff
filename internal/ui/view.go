package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/yparf/ycompare/internal/tree"
)

const (
	resetSGR = "\x1b[m"
	repoIcon = "*"
	warnIcon = "⚠"
)

var (
	styleAdded    = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	styleModified = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	styleDeleted  = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	styleRenamed  = lipgloss.NewStyle().Foreground(lipgloss.Color("4"))
	styleDir      = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	styleRepo     = styleDir.Bold(true)
	styleDim      = lipgloss.NewStyle().Faint(true)
	styleError    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	styleHeader   = lipgloss.NewStyle().Bold(true)
	styleFocused  = lipgloss.NewStyle().Bold(true).Reverse(true)
	styleBorder   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	styleCursor   = lipgloss.NewStyle().Reverse(true)
	styleCursorBg = lipgloss.NewStyle().Background(lipgloss.Color("237"))
	styleStatus   = lipgloss.NewStyle().Reverse(true)
)

func (m *Model) View() string {
	if !m.ready {
		return ""
	}
	if m.showHelp {
		return strings.Join(m.viewHelp(m.width, m.height-1), "\n") + "\n" + m.viewStatus()
	}
	sw, dw := m.getSidebarWidth(), m.getDiffWidth()
	if m.fullDiff {
		return strings.Join(m.viewDiff(dw, m.height-1), "\n") + "\n" + m.viewStatus()
	}
	sidebar := m.viewSidebar(sw, m.height-1)
	diff := m.viewDiff(dw, m.height-1)
	border := styleBorder.Render("│")
	var b strings.Builder
	for i := 0; i < m.height-1; i++ {
		b.WriteString(sidebar[i])
		b.WriteString(border)
		b.WriteString(diff[i])
		b.WriteByte('\n')
	}
	b.WriteString(m.viewStatus())
	return b.String()
}

// Sidebar.

// viewSidebar draws the fixed header row and the tree below it.
func (m *Model) viewSidebar(width, height int) []string {
	lines := make([]string, height)
	if height == 0 {
		return lines
	}
	lines[0] = m.viewSidebarHeader(width)
	rows := lines[1:]
	sidebarLines := m.buildSidebarLines()
	for i := range rows {
		line := m.sideTop + i
		if line >= len(sidebarLines) || sidebarLines[line] < 0 {
			rows[i] = strings.Repeat(" ", width)
			continue
		}
		idx := sidebarLines[line]
		rows[i] = m.viewRow(m.rows[idx], width, idx == m.cursor)
	}
	if len(m.rows) == 0 && len(rows) > 0 {
		msg := "no changes"
		if m.filter != "" {
			msg = "no matches"
		}
		rows[0] = padRight(styleDim.Render(msg), width)
	}
	return lines
}

func (m *Model) viewSidebarHeader(width int) string {
	files := len(tree.ListFiles(m.roots))
	left := fmt.Sprintf("%d files · %d repos", files, m.countRepos())
	right := fmt.Sprintf("✓ %d/%d", m.countViewed(), files)
	inner := width - 2
	gap := inner - ansi.StringWidth(left) - ansi.StringWidth(right)
	text := left + strings.Repeat(" ", max(1, gap)) + right
	if gap < 1 {
		text = left
	}
	return m.renderPaneHeader(text, width, m.focus == FocusSidebar)
}

// renderPaneHeader draws a pane's top row. The focused pane gets an accent
// background across its full width.
func (m *Model) renderPaneHeader(text string, width int, focused bool) string {
	line := padRight(" "+ansi.Truncate(text, max(1, width-2), "…"), width)
	if focused {
		return styleFocused.Render(line)
	}
	return styleHeader.Render(line)
}

func (m *Model) viewRow(r tree.Row, width int, selected bool) string {
	n := r.Node
	indent := buildGuides(r.Lasts)
	var prefix, name string
	switch n.Kind {
	case tree.NodeFile:
		name = n.Name
	case tree.NodeRepo:
		prefix = repoIcon + " "
		name = n.Name
		if !isBrokenRepo(n) && len(n.Children) == 0 {
			name += " (no changes)"
		}
		if !n.Expanded && len(n.Children) > 0 && m.filter == "" {
			name += " …"
		}
	default:
		name = n.Name + "/"
		if !n.Expanded && m.filter == "" {
			name += " …"
		}
	}
	letter, letterStyle := buildStatusLetter(n)
	stats := buildStats(n)
	sep := ""
	if stats != "" {
		sep = "  "
	}
	rightWidth := ansi.StringWidth(stats+sep) + 1
	fixed := ansi.StringWidth(indent + prefix)
	name = ansi.Truncate(name, max(1, width-fixed-rightWidth-1), "…")
	gap := strings.Repeat(" ", max(1, width-fixed-ansi.StringWidth(name)-rightWidth))
	dim := n.Noise || m.viewed.IsAllViewed(n)

	if selected {
		style := styleCursorBg
		if m.focus == FocusSidebar {
			style = styleCursor
		}
		plain := indent + prefix + name + gap + stats + sep + letter
		return style.Render(padRight(ansi.Truncate(plain, width, ""), width))
	}
	if dim {
		plain := indent + prefix + name + gap + stats + sep + letter
		return styleDim.Render(padRight(ansi.Truncate(plain, width, ""), width))
	}

	var b strings.Builder
	b.WriteString(styleBorder.Render(indent))
	switch {
	case n.Kind == tree.NodeRepo && isBrokenRepo(n):
		b.WriteString(styleError.Render(prefix + name))
	case n.Kind == tree.NodeRepo:
		b.WriteString(styleRepo.Render(prefix + name))
	case n.IsContainer():
		b.WriteString(styleDir.Render(name))
	default:
		b.WriteString(name)
	}
	b.WriteString(gap)
	b.WriteString(colorStats(n))
	b.WriteString(sep)
	b.WriteString(letterStyle.Render(letter))
	return padRight(ansi.Truncate(b.String(), width, ""), width)
}

// isBrokenRepo reports whether a repo row stands for a missing worktree or
// one where git failed. Its details are shown in the diff pane.
func isBrokenRepo(n *tree.Node) bool {
	return n.Kind == tree.NodeRepo && (n.Worktree.Missing || n.Worktree.Err != nil)
}

// buildGuides draws the compact tree guides for a row: "│ " or "  " for
// each ancestor level, then "├ " or "└ " for the row itself.
func buildGuides(lasts []bool) string {
	var b strings.Builder
	for i, last := range lasts {
		switch {
		case i == len(lasts)-1 && last:
			b.WriteString("└ ")
		case i == len(lasts)-1:
			b.WriteString("├ ")
		case last:
			b.WriteString("  ")
		default:
			b.WriteString("│ ")
		}
	}
	return b.String()
}

// buildStatusLetter returns the one-column status of a row: the git status
// of a file, the summed status of a container, or ⚠ for a broken repo.
func buildStatusLetter(n *tree.Node) (string, lipgloss.Style) {
	if isBrokenRepo(n) {
		return warnIcon, styleError
	}
	status := tree.GetStatus(n)
	switch status {
	case 0:
		return " ", lipgloss.NewStyle()
	case 'A':
		return "A", styleAdded
	case 'D':
		return "D", styleDeleted
	case 'R', 'T':
		return string(status), styleRenamed
	}
	return string(status), styleModified
}

// buildStats returns "+N −M" with zero parts left out. Binary files have
// no line counts, so they get an empty string.
func buildStats(n *tree.Node) string {
	if n.File != nil && n.File.Binary {
		return ""
	}
	var parts []string
	if n.Added > 0 {
		parts = append(parts, fmt.Sprintf("+%d", n.Added))
	}
	if n.Deleted > 0 {
		parts = append(parts, fmt.Sprintf("−%d", n.Deleted))
	}
	return strings.Join(parts, " ")
}

func colorStats(n *tree.Node) string {
	if n.File != nil && n.File.Binary {
		return ""
	}
	var parts []string
	if n.Added > 0 {
		parts = append(parts, styleAdded.Render(fmt.Sprintf("+%d", n.Added)))
	}
	if n.Deleted > 0 {
		parts = append(parts, styleDeleted.Render(fmt.Sprintf("−%d", n.Deleted)))
	}
	return strings.Join(parts, " ")
}

// Diff pane.

func (m *Model) viewDiff(width, height int) []string {
	lines := make([]string, height)
	blank := strings.Repeat(" ", width)
	for i := range lines {
		lines[i] = blank
	}
	if height == 0 {
		return lines
	}
	if m.brokenRepo != nil {
		return m.viewBrokenRepo(lines, width)
	}
	n := m.diff.node
	if n == nil {
		lines[0] = m.renderPaneHeader("no file selected", width, m.focus == FocusDiff)
		return lines
	}
	lines[0] = m.renderPaneHeader(m.buildDiffHeader(n), width, m.focus == FocusDiff)
	body := lines[1:]
	switch {
	case m.diff.loading:
		body[0] = padRight(styleDim.Render("rendering…"), width)
	case m.diff.err != nil:
		body[0] = padRight(styleError.Render(ansi.Truncate("error: "+m.diff.err.Error(), width, "…")), width)
	default:
		for i := range body {
			idx := m.diff.y + i
			if idx >= len(m.diff.lines) {
				break
			}
			cut := ansi.Cut(m.diff.lines[idx], m.diff.x, m.diff.x+width)
			body[i] = padRight(cut+resetSGR, width)
		}
	}
	return lines
}

func (m *Model) viewBrokenRepo(lines []string, width int) []string {
	wt := m.brokenRepo.Worktree
	kind, msg := "error", ""
	if wt.Missing {
		kind, msg = "missing", "worktree not found: "+wt.Dir
	} else {
		msg = wt.Err.Error()
	}
	lines[0] = m.renderPaneHeader(repoIcon+" "+wt.Label+"  "+kind, width, m.focus == FocusDiff)
	wrapped := strings.Split(lipgloss.NewStyle().Width(max(1, width-4)).Render(msg), "\n")
	for i, l := range wrapped {
		if i+1 >= len(lines) {
			break
		}
		lines[i+1] = padRight(" "+styleError.Render(warnIcon)+" "+l, width)
		if i > 0 {
			lines[i+1] = padRight("   "+l, width)
		}
	}
	return lines
}

func (m *Model) buildDiffHeader(n *tree.Node) string {
	f := n.File
	label := f.Worktree.Label + "/" + f.Path
	if f.OldPath != f.Path {
		label = f.Worktree.Label + "/" + f.OldPath + " → " + f.Path
	}
	parts := []string{label, f.Kind.String()}
	if stats := buildStats(n); stats != "" {
		parts = append(parts, stats)
	}
	if m.ignoreSpace {
		parts = append(parts, "ws ignored")
	}
	if m.viewed[f] {
		parts = append(parts, "✓")
	}
	if m.fullDiff {
		parts = append(parts, fmt.Sprintf("✓ %d/%d", m.countViewed(), len(tree.ListFiles(m.roots))))
	}
	return strings.Join(parts, "  ")
}

// Status bar.

func (m *Model) viewStatus() string {
	if m.filtering {
		return styleStatus.Render(padRight(ansi.Truncate("/"+m.filter+"█", m.width, ""), m.width))
	}
	var left []string
	if m.filter != "" {
		left = append(left, "filter:"+m.filter)
	}
	if m.pending != "" {
		left = append(left, m.pending)
	}
	if m.notice != "" {
		left = append(left, m.notice)
	}
	text := strings.Join(left, "  ")
	hints := "j/k move  n/p hunk  N/P file  v viewed  e editor  / filter  ? help  q quit"
	switch {
	case m.fullDiff:
		hints = "enter sidebar  " + hints
	case m.focus == FocusDiff:
		hints = "enter full  " + hints
	}
	if ansi.StringWidth(text)+2+ansi.StringWidth(hints) <= m.width {
		text += strings.Repeat(" ", m.width-ansi.StringWidth(text)-ansi.StringWidth(hints)) + hints
	}
	return styleStatus.Render(padRight(ansi.Truncate(text, m.width, "…"), m.width))
}

func padRight(s string, width int) string {
	if w := ansi.StringWidth(s); w < width {
		return s + strings.Repeat(" ", width-w)
	}
	return s
}
