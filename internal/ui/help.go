package ui

import (
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// actionHelp describes every bound action. The help screen is built from
// the keymap tables, so a binding without a description fails the tests.
var actionHelp = map[Action]string{
	ActionToggleFocus:      "toggle focus",
	ActionFocusSidebar:     "focus sidebar",
	ActionFocusDiff:        "focus diff pane",
	ActionNextFile:         "next file",
	ActionPrevFile:         "previous file",
	ActionNextHunk:         "next hunk",
	ActionPrevHunk:         "previous hunk",
	ActionHalfPageDown:     "scroll diff half page down",
	ActionHalfPageUp:       "scroll diff half page up",
	ActionPageDown:         "scroll diff page down",
	ActionPageUp:           "scroll diff page up",
	ActionLineDown:         "scroll diff line down",
	ActionLineUp:           "scroll diff line up",
	ActionToggleViewed:     "toggle viewed",
	ActionOpenEditor:       "open in $EDITOR",
	ActionFilter:           "filter",
	ActionHelp:             "toggle this help",
	ActionQuit:             "quit",
	ActionCursorDown:       "cursor down",
	ActionCursorUp:         "cursor up",
	ActionCursorFirst:      "first row",
	ActionCursorLast:       "last row",
	ActionCollapseOrParent: "collapse dir, or go to parent",
	ActionExpandOrEnter:    "expand dir; on a file, focus diff",
	ActionToggleOrEnter:    "toggle dir; on a file, focus diff",
	ActionFoldClose:        "collapse",
	ActionFoldOpen:         "open",
	ActionFoldToggle:       "toggle fold",
	ActionFoldCloseAll:     "collapse all",
	ActionFoldOpenAll:      "open all",
	ActionToggleSidebar:    "hide or show sidebar (full-width diff)",
	ActionScrollTop:        "top",
	ActionScrollBottom:     "bottom",
	ActionScrollLeft:       "scroll left 8 columns",
	ActionScrollRight:      "scroll right 8 columns",
	ActionScrollHome:       "horizontal offset to 0",
}

type helpEntry struct {
	keys string
	desc string
}

type helpSection struct {
	title   string
	entries []helpEntry
}

// buildHelpSections groups the keys of each table by action, in action
// order. Keys of one action are joined, the shortest first.
func buildHelpSections() []helpSection {
	return []helpSection{
		{title: "Global", entries: buildHelpEntries(globalKeys)},
		{title: "Sidebar", entries: buildHelpEntries(sidebarKeys)},
		{title: "Diff pane", entries: buildHelpEntries(diffKeys)},
	}
}

func buildHelpEntries(keys map[string]Action) []helpEntry {
	byAction := make(map[Action][]string)
	for k, a := range keys {
		byAction[a] = append(byAction[a], strings.ReplaceAll(k, " ", ""))
	}
	actions := make([]Action, 0, len(byAction))
	for a := range byAction {
		actions = append(actions, a)
	}
	sort.Slice(actions, func(i, j int) bool { return actions[i] < actions[j] })
	entries := make([]helpEntry, 0, len(actions))
	for _, a := range actions {
		names := byAction[a]
		sort.Slice(names, func(i, j int) bool {
			if len(names[i]) != len(names[j]) {
				return len(names[i]) < len(names[j])
			}
			return names[i] < names[j]
		})
		entries = append(entries, helpEntry{keys: strings.Join(names, " / "), desc: actionHelp[a]})
	}
	return entries
}

// handleHelpKey handles keys while the help screen is open: it scrolls,
// closes or quits, and ignores everything else.
func (m *Model) handleHelpKey(key string) tea.Cmd {
	switch key {
	case "?", "esc", "q":
		m.showHelp = false
		m.helpTop = 0
	case "ctrl+c":
		return tea.Quit
	case "j", "down":
		m.helpTop++
	case "k", "up":
		m.helpTop = max(0, m.helpTop-1)
	}
	return nil
}

var (
	styleHelpTitle = lipgloss.NewStyle().Bold(true).Underline(true)
	styleHelpKey   = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
)

func renderHelpSection(s helpSection) string {
	keyWidth := 0
	for _, e := range s.entries {
		keyWidth = max(keyWidth, ansi.StringWidth(e.keys))
	}
	lines := []string{styleHelpTitle.Render(s.title), ""}
	for _, e := range s.entries {
		lines = append(lines, styleHelpKey.Render(padRight(e.keys, keyWidth))+"  "+e.desc)
	}
	return strings.Join(lines, "\n")
}

// viewHelp lays the sections out side by side when they fit, else stacked.
// The result is cut to height starting at helpTop.
func (m *Model) viewHelp(width, height int) []string {
	sections := buildHelpSections()
	blocks := make([]string, len(sections))
	total := 0
	for i, s := range sections {
		blocks[i] = renderHelpSection(s)
		total += lipgloss.Width(blocks[i])
	}
	const gap = 4
	var body string
	if total+gap*(len(blocks)-1)+2 <= width {
		parts := make([]string, 0, 2*len(blocks))
		for i, b := range blocks {
			if i > 0 {
				parts = append(parts, strings.Repeat(" ", gap))
			}
			parts = append(parts, b)
		}
		body = lipgloss.JoinHorizontal(lipgloss.Top, parts...)
	} else {
		body = strings.Join(blocks, "\n\n")
	}
	all := strings.Split(body, "\n")
	footer := styleDim.Render("? / esc / q close · j/k scroll")
	all = append([]string{"", footer, ""}, all...)

	m.helpTop = max(0, min(m.helpTop, len(all)-height))
	lines := make([]string, height)
	for i := range lines {
		idx := m.helpTop + i
		if idx >= len(all) {
			lines[i] = strings.Repeat(" ", width)
			continue
		}
		lines[i] = padRight(ansi.Truncate("  "+all[idx], width, ""), width)
	}
	return lines
}
