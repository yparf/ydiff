package ui

import "strings"

// Focus is the pane that receives pane-specific keys.
type Focus int

const (
	FocusSidebar Focus = iota
	FocusDiff
)

func (f Focus) String() string {
	if f == FocusDiff {
		return "DIFF"
	}
	return "SIDEBAR"
}

// Action is what a key sequence does.
type Action int

const (
	ActionNone Action = iota
	ActionToggleFocus
	ActionFocusSidebar
	ActionFocusDiff
	ActionNextFile
	ActionPrevFile
	ActionNextHunk
	ActionPrevHunk
	ActionHalfPageDown
	ActionHalfPageUp
	ActionPageDown
	ActionPageUp
	ActionLineDown
	ActionLineUp
	ActionToggleViewed
	ActionToggleSpace
	ActionOpenEditor
	ActionFilter
	ActionHelp
	ActionQuit

	ActionCursorDown
	ActionCursorUp
	ActionCursorFirst
	ActionCursorLast
	ActionCollapseOrParent
	ActionExpandOrEnter
	ActionFoldClose
	ActionFoldOpen
	ActionFoldToggle
	ActionFoldCloseAll
	ActionFoldOpenAll

	ActionScrollTop
	ActionScrollBottom
	ActionScrollLeft
	ActionScrollRight
	ActionScrollHome
)

var globalKeys = map[string]Action{
	"tab":    ActionToggleFocus,
	"ctrl+h": ActionFocusSidebar,
	"ctrl+l": ActionFocusDiff,
	"n":      ActionNextFile,
	"p":      ActionPrevFile,
	"] c":    ActionNextHunk,
	"[ c":    ActionPrevHunk,
	"ctrl+d": ActionHalfPageDown,
	"ctrl+u": ActionHalfPageUp,
	"ctrl+f": ActionPageDown,
	"ctrl+b": ActionPageUp,
	"ctrl+e": ActionLineDown,
	"ctrl+y": ActionLineUp,
	"v":      ActionToggleViewed,
	"w":      ActionToggleSpace,
	"e":      ActionOpenEditor,
	"/":      ActionFilter,
	"?":      ActionHelp,
	"q":      ActionQuit,
	"ctrl+c": ActionQuit,
}

var sidebarKeys = map[string]Action{
	"j":     ActionCursorDown,
	"down":  ActionCursorDown,
	"k":     ActionCursorUp,
	"up":    ActionCursorUp,
	"g g":   ActionCursorFirst,
	"G":     ActionCursorLast,
	"h":     ActionCollapseOrParent,
	"left":  ActionCollapseOrParent,
	"l":     ActionExpandOrEnter,
	"right": ActionExpandOrEnter,
	"enter": ActionExpandOrEnter,
	"z c":   ActionFoldClose,
	"z o":   ActionFoldOpen,
	"z a":   ActionFoldToggle,
	"z M":   ActionFoldCloseAll,
	"z R":   ActionFoldOpenAll,
}

var diffKeys = map[string]Action{
	"j":     ActionLineDown,
	"down":  ActionLineDown,
	"k":     ActionLineUp,
	"up":    ActionLineUp,
	"g g":   ActionScrollTop,
	"G":     ActionScrollBottom,
	"h":     ActionScrollLeft,
	"left":  ActionScrollLeft,
	"l":     ActionScrollRight,
	"right": ActionScrollRight,
	"0":     ActionScrollHome,
	"esc":   ActionFocusSidebar,
}

// ResolveKey maps a key, typed after the pending prefix, to an action.
// Sequences are key names joined by spaces, such as "g g". When
// the sequence is the prefix of a longer binding it returns [ActionNone]
// and the new pending prefix. An unknown sequence clears the prefix.
func ResolveKey(focus Focus, pending, key string) (Action, string) {
	seq := key
	if pending != "" {
		seq = pending + " " + key
	}
	paneKeys := sidebarKeys
	if focus == FocusDiff {
		paneKeys = diffKeys
	}
	if a, ok := paneKeys[seq]; ok {
		return a, ""
	}
	if a, ok := globalKeys[seq]; ok {
		return a, ""
	}
	if isPrefix(paneKeys, seq) || isPrefix(globalKeys, seq) {
		return ActionNone, seq
	}
	if pending != "" {
		// A broken sequence: try the key on its own, like vim does for a
		// fresh prefix such as "g" after "z".
		return ResolveKey(focus, "", key)
	}
	return ActionNone, ""
}

func isPrefix(keys map[string]Action, seq string) bool {
	for k := range keys {
		if strings.HasPrefix(k, seq+" ") {
			return true
		}
	}
	return false
}
