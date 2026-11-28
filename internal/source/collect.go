package source

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
)

// Collect loads the changed files of every spec in parallel. Specs whose
// directory is missing come back with Missing set; git failures are stored
// in [Worktree.Err].
func Collect(ctx context.Context, specs []Spec) []*Worktree {
	worktrees := make([]*Worktree, len(specs))
	var wg sync.WaitGroup
	for i, spec := range specs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			worktrees[i] = collectWorktree(ctx, spec)
		}()
	}
	wg.Wait()
	return worktrees
}

func collectWorktree(ctx context.Context, spec Spec) *Worktree {
	wt := &Worktree{Spec: spec}
	if info, err := os.Stat(spec.Dir); err != nil || !info.IsDir() {
		wt.Missing = true
		return wt
	}
	files, err := loadFiles(ctx, wt)
	if err != nil {
		wt.Err = err
		return wt
	}
	wt.Files = files
	return wt
}

func loadFiles(ctx context.Context, wt *Worktree) ([]*ChangedFile, error) {
	rawOut, err := RunGit(ctx, wt.Dir, nil, "diff", "--raw", "-z", "-M", "--no-abbrev", wt.Before, wt.After)
	if err != nil {
		return nil, err
	}
	raws, err := ParseRaw(rawOut)
	if err != nil {
		return nil, err
	}
	numOut, err := RunGit(ctx, wt.Dir, nil, "diff", "--numstat", "-z", "-M", wt.Before, wt.After)
	if err != nil {
		return nil, err
	}
	nums, err := ParseNumstat(numOut)
	if err != nil {
		return nil, err
	}
	numByPath := make(map[string]NumstatEntry, len(nums))
	for _, n := range nums {
		numByPath[n.Path] = n
	}

	paths := make([]string, 0, len(raws))
	for _, r := range raws {
		paths = append(paths, r.Path)
	}
	attrs, err := loadAttrs(ctx, wt.Dir, paths)
	if err != nil {
		return nil, err
	}

	files := make([]*ChangedFile, 0, len(raws))
	for _, r := range raws {
		n := numByPath[r.Path]
		a := attrs[r.Path]
		files = append(files, &ChangedFile{
			Worktree: wt,
			Kind:     detectKind(r, n.Binary),
			Status:   r.Status,
			Score:    r.Score,
			OldMode:  r.OldMode,
			NewMode:  r.NewMode,
			OldBlob:  r.OldBlob,
			NewBlob:  r.NewBlob,
			OldPath:  r.OldPath,
			Path:     r.Path,
			Added:    n.Added,
			Deleted:  n.Deleted,
			Binary:   n.Binary,
			Noise:    a.Generated || a.Vendored || a.NoDiff,
			NoDiff:   a.NoDiff,
		})
	}
	return files, nil
}

func loadAttrs(ctx context.Context, dir string, paths []string) (map[string]Attrs, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	var stdin bytes.Buffer
	for _, p := range paths {
		stdin.WriteString(p)
		stdin.WriteByte(0)
	}
	out, err := RunGit(ctx, dir, &stdin, "check-attr", "-z", "--stdin", "linguist-generated", "linguist-vendored", "diff")
	if err != nil {
		return nil, err
	}
	return ParseCheckAttr(out)
}

// RunGit runs git in dir and returns its stdout. On failure the error holds
// the first line of stderr.
func RunGit(ctx context.Context, dir string, stdin *bytes.Buffer, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	if stdin != nil {
		cmd.Stdin = stdin
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			msg, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
			if msg != "" {
				return nil, errors.New(msg)
			}
		}
		return nil, fmt.Errorf("git %s: %w", args[0], err)
	}
	return out, nil
}
