package ui

import (
	"fmt"
	"path"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/egorparfenenko/cdiff/internal/source"
	"github.com/egorparfenenko/cdiff/internal/tree"
)

const (
	resetSGR = "\x1b[m"
	repoIcon = "◆"
)

var (
	styleAdded    = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	styleModified = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	styleDeleted  = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	styleRenamed  = lipgloss.NewStyle().Foreground(lipgloss.Color("4"))
	styleDim      = lipgloss.NewStyle().Faint(true)
	styleError    = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	styleHeader   = lipgloss.NewStyle().Bold(true)
	styleFocused  = lipgloss.NewStyle().Bold(true).Background(lipgloss.Color("4")).Foreground(lipgloss.Color("15"))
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
	indent := strings.Repeat("  ", r.Depth)
	var prefix, name, suffix string
	var prefixStyle lipgloss.Style
	switch n.Kind {
	case tree.NodeFile:
		prefix, prefixStyle = buildStatusPrefix(n.File, m.viewed[n.File])
		name = n.Name
		if n.File.Kind == source.KindRenamed {
			name += " ← " + describeOldName(n.File)
		}
	case tree.NodeGroup:
		prefix = buildArrow(n)
		name = fmt.Sprintf("%s (%d)", n.Name, tree.CountFiles(n))
	case tree.NodeRepo:
		prefix = buildArrow(n)
		name = n.Name
		if n.Worktree.IsNew {
			name += " [new]"
		}
		switch {
		case n.Worktree.Missing:
			prefix = "  "
			suffix = "⚠ missing"
		case n.Worktree.Err != nil:
			prefix = "  "
			suffix = "⚠ " + n.Worktree.Err.Error()
		case len(n.Children) == 0:
			suffix = "(no changes)"
		}
		prefix += repoIcon + " "
	default:
		prefix = buildArrow(n)
		name = n.Name
	}
	stats := buildStats(n)
	dim := n.Noise || m.viewed.IsAllViewed(n)

	fixed := ansi.StringWidth(indent + prefix)
	statsWidth := ansi.StringWidth(stats)
	avail := width - fixed - statsWidth
	if statsWidth > 0 {
		avail--
	}
	if suffix != "" {
		name += " " + suffix
	}
	name = ansi.Truncate(name, max(1, avail), "…")
	gap := max(1, width-fixed-ansi.StringWidth(name)-statsWidth)
	if statsWidth == 0 {
		gap = max(0, width-fixed-ansi.StringWidth(name))
	}

	if selected {
		style := styleCursorBg
		if m.focus == FocusSidebar {
			style = styleCursor
		}
		plain := indent + prefix + name + strings.Repeat(" ", gap) + stats
		return style.Render(padRight(ansi.Truncate(plain, width, ""), width))
	}

	var b strings.Builder
	b.WriteString(indent)
	if n.Kind == tree.NodeFile && !dim {
		b.WriteString(prefixStyle.Render(prefix))
	} else {
		b.WriteString(prefix)
	}
	switch {
	case n.Kind == tree.NodeRepo && (n.Worktree.Err != nil || n.Worktree.Missing):
		b.WriteString(styleError.Render(name))
	case n.Kind == tree.NodeRepo:
		b.WriteString(styleHeader.Render(name))
	default:
		b.WriteString(name)
	}
	b.WriteString(strings.Repeat(" ", gap))
	if !dim {
		b.WriteString(colorStats(n))
	} else {
		b.WriteString(stats)
	}
	line := padRight(ansi.Truncate(b.String(), width, ""), width)
	if dim {
		return styleDim.Render(ansi.Strip(line))
	}
	return line
}

func buildArrow(n *tree.Node) string {
	if n.Expanded {
		return "▾ "
	}
	return "▸ "
}

func buildStatusPrefix(f *source.ChangedFile, viewed bool) (string, lipgloss.Style) {
	mark := " "
	if viewed {
		mark = "✓"
	}
	var style lipgloss.Style
	switch f.Status {
	case 'A':
		style = styleAdded
	case 'D':
		style = styleDeleted
	case 'R', 'T':
		style = styleRenamed
	default:
		style = styleModified
	}
	return string(f.Status) + mark + " ", style
}

func describeOldName(f *source.ChangedFile) string {
	if path.Dir(f.OldPath) == path.Dir(f.Path) {
		return path.Base(f.OldPath)
	}
	return f.OldPath
}

func buildStats(n *tree.Node) string {
	if n.File != nil && n.File.Binary {
		return "bin"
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
		return "bin"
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
	if m.viewed[f] {
		parts = append(parts, "✓")
	}
	return strings.Join(parts, "  ")
}

// Status bar.

func (m *Model) viewStatus() string {
	if m.filtering {
		return styleStatus.Render(padRight(ansi.Truncate("/"+m.filter+"█", m.width, ""), m.width))
	}
	ws := "off"
	if m.ignoreSpace {
		ws = "on"
	}
	left := []string{"ws:" + ws}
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
	hints := "j/k move  n/p file  ]c/[c hunk  v viewed  w ws  e edit  / filter  ? help  q quit"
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
