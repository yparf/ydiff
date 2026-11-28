package render

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/yparf/ycompare/internal/source"
)

// TempDir owns $TMPDIR/ycompare-<pid>. Each render writes its sides into a
// fresh subdirectory so that concurrent renders never collide.
type TempDir struct {
	root string
	seq  atomic.Int64
}

func NewTempDir() *TempDir {
	return &TempDir{root: filepath.Join(os.TempDir(), "ycompare-"+strconv.Itoa(os.Getpid()))}
}

// Remove deletes the whole temp dir. Call it on exit.
func (t *TempDir) Remove() error {
	return os.RemoveAll(t.root)
}

// Sides holds the paths of the two sides of one file. A missing side is
// /dev/null.
type Sides struct {
	Dir string
	Old string
	New string
}

func (s *Sides) Remove() {
	_ = os.RemoveAll(s.Dir)
}

// WriteSides writes the old and new blobs of f to
// <root>/<n>/{old,new}/<path>, keeping the real file name.
func (t *TempDir) WriteSides(ctx context.Context, f *source.ChangedFile) (*Sides, error) {
	dir := filepath.Join(t.root, strconv.FormatInt(t.seq.Add(1), 10))
	sides := &Sides{Dir: dir, Old: os.DevNull, New: os.DevNull}
	var err error
	if hasBlob(f.OldBlob, f.OldMode) {
		if sides.Old, err = writeBlob(ctx, f.Worktree.Dir, f.OldBlob, filepath.Join(dir, "old", f.OldPath)); err != nil {
			sides.Remove()
			return nil, err
		}
	}
	if hasBlob(f.NewBlob, f.NewMode) {
		if sides.New, err = writeBlob(ctx, f.Worktree.Dir, f.NewBlob, filepath.Join(dir, "new", f.Path)); err != nil {
			sides.Remove()
			return nil, err
		}
	}
	return sides, nil
}

func hasBlob(sha, mode string) bool {
	return mode != source.ModeNone && strings.Trim(sha, "0") != ""
}

func writeBlob(ctx context.Context, repoDir, sha, dest string) (string, error) {
	content, err := source.RunGit(ctx, repoDir, nil, "cat-file", "blob", sha)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return "", fmt.Errorf("create temp dir: %w", err)
	}
	if err := os.WriteFile(dest, content, 0o600); err != nil {
		return "", fmt.Errorf("write temp file: %w", err)
	}
	return dest, nil
}
