package source

import (
	"fmt"
	"path/filepath"
	"strings"
)

// EmptyTree is the SHA of git's empty tree. It is used as the before side of
// a new worktree.
const EmptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// Spec is one parsed <dir>:<before>:<after> argument.
type Spec struct {
	Dir    string
	Label  string
	Before string
	After  string
	IsNew  bool
}

// ParseArgs parses <dir>:<before>:<after> arguments. Labels are made
// relative to cwd when dir is under it.
func ParseArgs(args []string, cwd string) ([]Spec, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("no worktrees given")
	}
	specs := make([]Spec, 0, len(args))
	for _, arg := range args {
		spec, err := parseArg(arg, cwd)
		if err != nil {
			return nil, err
		}
		specs = append(specs, spec)
	}
	return specs, nil
}

func parseArg(arg, cwd string) (Spec, error) {
	// Split from the right: SHAs never contain ':', a path might.
	afterIdx := strings.LastIndex(arg, ":")
	if afterIdx < 0 {
		return Spec{}, fmt.Errorf("malformed argument %q: want <dir>:<before>:<after>", arg)
	}
	beforeIdx := strings.LastIndex(arg[:afterIdx], ":")
	if beforeIdx < 0 {
		return Spec{}, fmt.Errorf("malformed argument %q: want <dir>:<before>:<after>", arg)
	}
	dir, before, after := arg[:beforeIdx], arg[beforeIdx+1:afterIdx], arg[afterIdx+1:]
	if dir == "" || !filepath.IsAbs(dir) {
		return Spec{}, fmt.Errorf("malformed argument %q: dir must be an absolute path", arg)
	}
	if after == "" {
		return Spec{}, fmt.Errorf("malformed argument %q: after is required", arg)
	}
	dir = filepath.Clean(dir)
	spec := Spec{Dir: dir, Label: buildLabel(dir, cwd), Before: before, After: after}
	if before == "" {
		spec.Before = EmptyTree
		spec.IsNew = true
	}
	return spec, nil
}

func buildLabel(dir, cwd string) string {
	if cwd == "" {
		return dir
	}
	rel, err := filepath.Rel(filepath.Clean(cwd), dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return dir
	}
	if rel == "." {
		return filepath.Base(dir)
	}
	return filepath.ToSlash(rel)
}
