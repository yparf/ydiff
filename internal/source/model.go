package source

// Kind is the kind of change of one file; it decides what the main pane shows.
type Kind int

const (
	KindAdded Kind = iota
	KindModified
	KindDeleted
	KindRenamed
	KindTypeChanged
	KindModeOnly
	KindSymlink
	KindSubmodule
	KindBinary
)

func (k Kind) String() string {
	switch k {
	case KindAdded:
		return "added"
	case KindModified:
		return "modified"
	case KindDeleted:
		return "deleted"
	case KindRenamed:
		return "renamed"
	case KindTypeChanged:
		return "type changed"
	case KindModeOnly:
		return "mode changed"
	case KindSymlink:
		return "symlink"
	case KindSubmodule:
		return "submodule"
	case KindBinary:
		return "binary"
	}
	return "unknown"
}

const (
	ModeNone      = "000000"
	ModeSymlink   = "120000"
	ModeSubmodule = "160000"
)

// Worktree is one worktree with the files changed between its before and
// after trees.
type Worktree struct {
	Spec
	Files []*ChangedFile
	// Err is set when git failed for this worktree, for example on a pruned SHA.
	Err error
	// Missing is set when the worktree directory does not exist.
	Missing bool
}

// ChangedFile is one changed path in a worktree. OldPath equals Path unless
// the file was renamed.
type ChangedFile struct {
	Worktree *Worktree
	Kind     Kind
	Status   byte
	Score    int
	OldMode  string
	NewMode  string
	OldBlob  string
	NewBlob  string
	OldPath  string
	Path     string
	Added    int
	Deleted  int
	Binary   bool
	// Noise is set for generated or vendored files and files with -diff.
	Noise  bool
	NoDiff bool
}

// GetDisplayPath returns label/path, the string the filter matches against.
func (f *ChangedFile) GetDisplayPath() string {
	return f.Worktree.Label + "/" + f.Path
}

// IsPureRename reports whether the file was renamed without content changes.
func (f *ChangedFile) IsPureRename() bool {
	return f.Kind == KindRenamed && f.Score == 100 && f.OldMode == f.NewMode
}

func detectKind(raw RawEntry, binary bool) Kind {
	switch {
	case raw.Status == 'T':
		return KindTypeChanged
	case raw.OldMode == ModeSubmodule || raw.NewMode == ModeSubmodule:
		return KindSubmodule
	case raw.OldMode == ModeSymlink || raw.NewMode == ModeSymlink:
		return KindSymlink
	case raw.Status == 'M' && raw.OldBlob == raw.NewBlob && raw.OldMode != raw.NewMode:
		return KindModeOnly
	case raw.Status == 'R':
		// Renames stay renames even when binary, so the header keeps the old name.
		return KindRenamed
	case binary:
		return KindBinary
	case raw.Status == 'A':
		return KindAdded
	case raw.Status == 'D':
		return KindDeleted
	}
	return KindModified
}
