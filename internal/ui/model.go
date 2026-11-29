// Package ui is the bubbletea program: sidebar tree, diff pane and status
// bar.
package ui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/yparf/ycompare/internal/render"
	"github.com/yparf/ycompare/internal/source"
	"github.com/yparf/ycompare/internal/tree"
)

const (
	resizeDelay   = 100 * time.Millisecond
	hScrollStep   = 8
	minSidebar    = 24
	maxSidebar    = 60
	sidebarPct    = 30
	reservedLines = 2 // diff header and status bar
)

type renderedMsg struct {
	key   render.CacheKey
	lines []string
	err   error
}

type resizeDoneMsg struct {
	seq int
}

type editorDoneMsg struct {
	err error
}

type diffState struct {
	key      render.CacheKey
	node     *tree.Node
	lines    []string
	plain    []string
	maxWidth int
	err      error
	loading  bool
	y, x     int
}

// Model is the root bubbletea model.
type Model struct {
	worktrees []*source.Worktree
	roots     []*tree.Node
	rows      []tree.Row
	svc       *render.Service

	focus   Focus
	pending string
	cursor  int
	sideTop int

	viewed      tree.Viewed
	ignoreSpace bool
	filter      string
	filtering   bool
	showHelp    bool
	fullDiff    bool // sidebar hidden, diff pane at full width
	helpTop     int

	diff diffState
	// brokenRepo is set while the cursor is on a missing or failed repo; the
	// diff pane then shows its error instead of the last file.
	brokenRepo *tree.Node

	width, height int
	ready         bool
	resizeSeq     int

	notice string
}

// NewModel builds the root model. ignoreSpace is fixed for the session and
// is passed to the renderer as [render.RenderOpts.IgnoreSpace].
func NewModel(worktrees []*source.Worktree, svc *render.Service, ignoreSpace bool) *Model {
	m := &Model{
		worktrees:   worktrees,
		roots:       tree.Build(worktrees),
		svc:         svc,
		viewed:      tree.Viewed{},
		ignoreSpace: ignoreSpace,
	}
	m.rows = tree.Flatten(m.roots, "")
	if files := m.listFiles(); len(files) > 0 {
		m.cursor = m.findRow(files[0])
	}
	return m
}

func (m *Model) Init() tea.Cmd {
	return tea.SetWindowTitle("ycompare")
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		cmd = m.handleResize(msg)
	case resizeDoneMsg:
		if msg.seq == m.resizeSeq {
			m.svc.ClearCache()
			cmd = m.reloadDiff()
		}
	case renderedMsg:
		cmd = m.handleRendered(msg)
	case editorDoneMsg:
		if msg.err != nil {
			m.notice = "editor: " + msg.err.Error()
		}
	case tea.KeyMsg:
		cmd = m.handleKey(msg)
	}
	m.scrollSidebarToCursor()
	return m, cmd
}

func (m *Model) handleResize(msg tea.WindowSizeMsg) tea.Cmd {
	m.width, m.height = msg.Width, msg.Height
	if !m.ready {
		m.ready = true
		return m.followCursor()
	}
	m.resizeSeq++
	seq := m.resizeSeq
	return tea.Tick(resizeDelay, func(time.Time) tea.Msg { return resizeDoneMsg{seq: seq} })
}

func (m *Model) handleRendered(msg renderedMsg) tea.Cmd {
	if msg.key != m.diff.key || !m.diff.loading {
		// Stale or a prefetch; the service already cached a success.
		return nil
	}
	m.setDiffLines(msg.lines, msg.err)
	return m.prefetchNext()
}

func (m *Model) handleKey(msg tea.KeyMsg) tea.Cmd {
	if m.filtering {
		return m.handleFilterKey(msg)
	}
	m.notice = ""
	if msg.Type != tea.KeyRunes || msg.Paste || msg.Alt {
		return m.resolveAndRun(msg.String())
	}
	// Bubbletea delivers runes typed in quick succession as one message,
	// so "gg" can arrive as a single key; resolve them one by one.
	var cmds []tea.Cmd
	for i, r := range msg.Runes {
		if m.filtering {
			return tea.Batch(append(cmds, m.handleFilterKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: msg.Runes[i:]}))...)
		}
		cmds = append(cmds, m.resolveAndRun(string(r)))
	}
	return tea.Batch(cmds...)
}

func (m *Model) resolveAndRun(key string) tea.Cmd {
	if m.showHelp {
		return m.handleHelpKey(key)
	}
	action, pending := ResolveKey(m.focus, m.pending, key)
	m.pending = pending
	return m.runAction(action)
}

func (m *Model) handleFilterKey(msg tea.KeyMsg) tea.Cmd {
	if msg.Alt && msg.Type == tea.KeyRunes {
		// The terminal merged esc with the next key; treat it as both.
		escCmd := m.handleFilterKey(tea.KeyMsg{Type: tea.KeyEsc})
		return tea.Batch(escCmd, m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: msg.Runes}))
	}
	switch msg.Type {
	case tea.KeyEnter:
		m.filtering = false
		return nil
	case tea.KeyEsc:
		m.filtering = false
		m.filter = ""
	case tea.KeyBackspace:
		if r := []rune(m.filter); len(r) > 0 {
			m.filter = string(r[:len(r)-1])
		}
	case tea.KeyCtrlC:
		return tea.Quit
	case tea.KeyRunes, tea.KeySpace:
		m.filter += string(msg.Runes)
	default:
		return nil
	}
	m.refreshRows(m.getCursorNode())
	if n := m.getCursorNode(); n == nil || n.Kind != tree.NodeFile {
		if files := m.listFiles(); len(files) > 0 {
			m.cursor = m.findRow(files[0])
		}
	}
	return m.followCursor()
}

func (m *Model) runAction(a Action) tea.Cmd {
	switch a {
	case ActionQuit:
		return tea.Quit
	case ActionToggleFocus:
		m.focus = 1 - m.focus
		if m.focus == FocusSidebar {
			return m.showSidebar()
		}
	case ActionFocusSidebar:
		m.focus = FocusSidebar
		return m.showSidebar()
	case ActionToggleSidebar:
		m.fullDiff = !m.fullDiff
		return m.reloadDiff()
	case ActionFocusDiff:
		m.focus = FocusDiff
	case ActionFilter:
		m.filtering = true
	case ActionHelp:
		m.showHelp = true
	case ActionNextFile:
		return m.jumpFile(1)
	case ActionPrevFile:
		return m.jumpFile(-1)
	case ActionToggleViewed:
		return m.toggleViewed()
	case ActionOpenEditor:
		return m.openEditor()

	case ActionNextHunk:
		m.jumpHunk(1)
	case ActionPrevHunk:
		m.jumpHunk(-1)
	case ActionHalfPageDown:
		m.scrollDiff(m.getBodyHeight() / 2)
	case ActionHalfPageUp:
		m.scrollDiff(-m.getBodyHeight() / 2)
	case ActionPageDown:
		m.scrollDiff(m.getBodyHeight())
	case ActionPageUp:
		m.scrollDiff(-m.getBodyHeight())
	case ActionLineDown:
		m.scrollDiff(1)
	case ActionLineUp:
		m.scrollDiff(-1)
	case ActionScrollTop:
		m.diff.y = 0
	case ActionScrollBottom:
		m.scrollDiff(len(m.diff.lines))
	case ActionScrollLeft:
		m.scrollDiffX(-hScrollStep)
	case ActionScrollRight:
		m.scrollDiffX(hScrollStep)
	case ActionScrollHome:
		m.diff.x = 0

	case ActionCursorDown:
		return m.moveCursor(m.cursor + 1)
	case ActionCursorUp:
		return m.moveCursor(m.cursor - 1)
	case ActionCursorFirst:
		return m.moveCursor(0)
	case ActionCursorLast:
		return m.moveCursor(len(m.rows) - 1)
	case ActionCollapseOrParent:
		return m.collapseOrParent()
	case ActionExpandOrEnter:
		return m.expandOrEnter()
	case ActionToggleOrEnter:
		if n := m.getCursorNode(); n != nil && n.Kind == tree.NodeFile {
			m.focus = FocusDiff
			return nil
		}
		return m.setFold(func(expanded bool) bool { return !expanded })
	case ActionFoldClose:
		return m.setFold(func(bool) bool { return false })
	case ActionFoldOpen:
		return m.setFold(func(bool) bool { return true })
	case ActionFoldToggle:
		return m.setFold(func(expanded bool) bool { return !expanded })
	case ActionFoldCloseAll:
		tree.SetExpandedAll(m.roots, false)
		m.refreshRows(m.getCursorNode())
		return m.followCursor()
	case ActionFoldOpenAll:
		tree.SetExpandedAll(m.roots, true)
		m.refreshRows(m.getCursorNode())
	}
	return nil
}

// Sidebar.

func (m *Model) getCursorNode() *tree.Node {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return nil
	}
	return m.rows[m.cursor].Node
}

func (m *Model) findRow(n *tree.Node) int {
	for i, r := range m.rows {
		if r.Node == n {
			return i
		}
	}
	return -1
}

// refreshRows rebuilds the visible rows and puts the cursor on keep, or on
// its closest visible ancestor.
func (m *Model) refreshRows(keep *tree.Node) {
	m.rows = tree.Flatten(m.roots, m.filter)
	m.cursor = 0
	for n := keep; n != nil; n = n.Parent {
		if i := m.findRow(n); i >= 0 {
			m.cursor = i
			return
		}
	}
}

func (m *Model) listFiles() []*tree.Node {
	var files []*tree.Node
	for _, f := range tree.ListFiles(m.roots) {
		if tree.IsMatch(f, m.filter) {
			files = append(files, f)
		}
	}
	return files
}

func (m *Model) moveCursor(i int) tea.Cmd {
	if len(m.rows) == 0 {
		return nil
	}
	m.cursor = max(0, min(i, len(m.rows)-1))
	return m.followCursor()
}

func (m *Model) collapseOrParent() tea.Cmd {
	n := m.getCursorNode()
	if n == nil {
		return nil
	}
	if n.IsContainer() && n.Expanded && m.filter == "" && len(n.Children) > 0 {
		n.Expanded = false
		m.refreshRows(n)
		return nil
	}
	if n.Parent != nil {
		m.refreshRows(n.Parent)
		return m.followCursor()
	}
	return nil
}

func (m *Model) expandOrEnter() tea.Cmd {
	n := m.getCursorNode()
	if n == nil {
		return nil
	}
	if n.Kind == tree.NodeFile {
		m.focus = FocusDiff
		return nil
	}
	n.Expanded = true
	m.refreshRows(n)
	return nil
}

func (m *Model) setFold(next func(expanded bool) bool) tea.Cmd {
	n := m.getCursorNode()
	if n == nil {
		return nil
	}
	if !n.IsContainer() {
		n = n.Parent
	}
	if n == nil {
		return nil
	}
	n.Expanded = next(n.Expanded)
	keep := m.getCursorNode()
	if !n.Expanded {
		keep = n
	}
	m.refreshRows(keep)
	return m.followCursor()
}

// buildSidebarLines maps sidebar lines to row indices. A blank line, marked
// -1, goes before every repo row.
func (m *Model) buildSidebarLines() []int {
	lines := make([]int, 0, len(m.rows)+len(m.roots))
	for i, r := range m.rows {
		if r.Node.Kind == tree.NodeRepo {
			lines = append(lines, -1)
		}
		lines = append(lines, i)
	}
	return lines
}

// scrollSidebarToCursor keeps the cursor line visible. sideTop counts
// sidebar lines, blank lines included. A repo row is shown with the blank
// line above it.
func (m *Model) scrollSidebarToCursor() {
	h := m.getBodyHeight()
	if h <= 0 {
		return
	}
	lines := m.buildSidebarLines()
	cursorLine := 0
	for i, idx := range lines {
		if idx == m.cursor {
			cursorLine = i
			break
		}
	}
	top := cursorLine
	if top > 0 && lines[top-1] == -1 {
		top--
	}
	if top < m.sideTop {
		m.sideTop = top
	}
	if cursorLine >= m.sideTop+h {
		m.sideTop = cursorLine - h + 1
	}
	m.sideTop = max(0, min(m.sideTop, len(lines)-h))
}

// Files.

func (m *Model) getCurrentFile() *tree.Node {
	if n := m.getCursorNode(); n != nil && n.Kind == tree.NodeFile {
		return n
	}
	return m.diff.node
}

func (m *Model) jumpFile(step int) tea.Cmd {
	files := m.listFiles()
	if len(files) == 0 {
		return nil
	}
	idx := -1
	for i, f := range files {
		if f == m.getCurrentFile() {
			idx = i
		}
	}
	next := idx + step
	if idx < 0 {
		next = 0
	}
	if next < 0 || next >= len(files) {
		return nil
	}
	return m.goToFile(files[next])
}

func (m *Model) goToFile(n *tree.Node) tea.Cmd {
	tree.ExpandAncestors(n)
	m.refreshRows(n)
	return m.followCursor()
}

func (m *Model) toggleViewed() tea.Cmd {
	n := m.getCurrentFile()
	if n == nil {
		return nil
	}
	if !m.viewed.Toggle(n.File) {
		return nil
	}
	if next := m.viewed.FindNextUnviewed(m.listFiles(), n); next != nil {
		return m.goToFile(next)
	}
	return nil
}

// countRepos returns the number of worktrees that exist.
func (m *Model) countRepos() int {
	count := 0
	for _, r := range m.roots {
		if !r.Worktree.Missing {
			count++
		}
	}
	return count
}

func (m *Model) countViewed() int {
	count := 0
	for _, f := range tree.ListFiles(m.roots) {
		if m.viewed[f.File] {
			count++
		}
	}
	return count
}

// Diff pane.

func (m *Model) getSidebarWidth() int {
	if m.fullDiff {
		return 0
	}
	return max(minSidebar, min(maxSidebar, m.width*sidebarPct/100))
}

func (m *Model) getDiffWidth() int {
	if m.fullDiff {
		return max(1, m.width)
	}
	return max(1, m.width-m.getSidebarWidth()-1)
}

// showSidebar brings back a hidden sidebar and renders the diff again at
// the narrower width.
func (m *Model) showSidebar() tea.Cmd {
	if !m.fullDiff {
		return nil
	}
	m.fullDiff = false
	return m.reloadDiff()
}

func (m *Model) getBodyHeight() int {
	return max(0, m.height-reservedLines)
}

func (m *Model) buildKey(n *tree.Node) render.CacheKey {
	return render.CacheKey{File: n.File, Width: m.getDiffWidth(), IgnoreSpace: m.ignoreSpace}
}

// followCursor shows the file under the cursor in the diff pane. The pane
// keeps its file when the cursor is on a directory.
func (m *Model) followCursor() tea.Cmd {
	n := m.getCursorNode()
	m.brokenRepo = nil
	if n != nil && isBrokenRepo(n) {
		m.brokenRepo = n
		return nil
	}
	if n == nil || n.Kind != tree.NodeFile || !m.ready {
		return nil
	}
	if n == m.diff.node {
		return nil
	}
	m.diff = diffState{node: n}
	return m.loadDiff()
}

// reloadDiff renders the shown file again with the current options,
// keeping the scroll position.
func (m *Model) reloadDiff() tea.Cmd {
	if m.diff.node == nil {
		return nil
	}
	return m.loadDiff()
}

func (m *Model) loadDiff() tea.Cmd {
	key := m.buildKey(m.diff.node)
	m.diff.key = key
	if lines, ok := m.svc.GetCached(key); ok {
		m.setDiffLines(lines, nil)
		return m.prefetchNext()
	}
	m.diff.loading = true
	return m.startRender(key)
}

func (m *Model) startRender(key render.CacheKey) tea.Cmd {
	svc := m.svc
	return func() tea.Msg {
		lines, err := svc.Render(context.Background(), key)
		return renderedMsg{key: key, lines: lines, err: err}
	}
}

func (m *Model) prefetchNext() tea.Cmd {
	files := tree.ListFiles(m.roots)
	for i, f := range files {
		if f != m.diff.node || i+1 >= len(files) {
			continue
		}
		key := m.buildKey(files[i+1])
		if _, ok := m.svc.GetCached(key); ok {
			return nil
		}
		return m.startRender(key)
	}
	return nil
}

func (m *Model) setDiffLines(lines []string, err error) {
	m.diff.loading = false
	m.diff.err = err
	m.diff.lines = lines
	m.diff.plain = make([]string, len(lines))
	m.diff.maxWidth = 0
	for i, l := range lines {
		m.diff.plain[i] = ansi.Strip(l)
		m.diff.maxWidth = max(m.diff.maxWidth, ansi.StringWidth(m.diff.plain[i]))
	}
	m.scrollDiff(0)
	m.scrollDiffX(0)
}

// scrollDiff moves the diff view by delta lines. The view normally stops
// when the last line reaches the bottom, but a hunk jump may put a hunk near
// the end at the top. From there it can still scroll up, but not further down.
func (m *Model) scrollDiff(delta int) {
	maxY := max(0, len(m.diff.lines)-m.getBodyHeight(), min(m.diff.y, len(m.diff.lines)-1))
	m.diff.y = max(0, min(m.diff.y+delta, maxY))
}

func (m *Model) scrollDiffX(delta int) {
	maxX := max(0, m.diff.maxWidth-m.getDiffWidth())
	m.diff.x = max(0, min(m.diff.x+delta, maxX))
}

func (m *Model) jumpHunk(dir int) {
	for i := m.diff.y + dir; i >= 0 && i < len(m.diff.plain); i += dir {
		if m.svc.IsHunkStart(m.diff.plain[i]) {
			m.diff.y = i
			m.scrollDiff(0)
			return
		}
	}
}
