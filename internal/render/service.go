package render

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egorparfenenko/cdiff/internal/source"
)

const (
	MaxLines = 20000
	Timeout  = 10 * time.Second
)

// CacheKey identifies one rendered result.
type CacheKey struct {
	File        *source.ChangedFile
	Width       int
	IgnoreSpace bool
}

// Service renders the main pane body of a file: it handles the change
// kinds that need no renderer, applies the timeout and line limit, and
// caches results. It is safe for concurrent use.
type Service struct {
	renderer Renderer
	mu       sync.Mutex
	cache    map[CacheKey][]string
}

func NewService(r Renderer) *Service {
	return &Service{renderer: r, cache: make(map[CacheKey][]string)}
}

func (s *Service) IsHunkStart(plainLine string) bool {
	return s.renderer.IsHunkStart(plainLine)
}

// GetCached returns a cached result without rendering.
func (s *Service) GetCached(key CacheKey) ([]string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	lines, ok := s.cache[key]
	return lines, ok
}

// ClearCache drops every cached result, for example after a resize.
func (s *Service) ClearCache() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cache = make(map[CacheKey][]string)
}

// Render returns the body lines for key, from the cache when possible.
// Errors are not cached.
func (s *Service) Render(ctx context.Context, key CacheKey) ([]string, error) {
	if lines, ok := s.GetCached(key); ok {
		return lines, nil
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	lines, err := s.buildBody(ctx, key.File, RenderOpts{Width: key.Width, IgnoreSpace: key.IgnoreSpace})
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("renderer timed out after %s", Timeout)
		}
		return nil, err
	}
	lines = truncateLines(lines)
	s.mu.Lock()
	s.cache[key] = lines
	s.mu.Unlock()
	return lines, nil
}

func (s *Service) buildBody(ctx context.Context, f *source.ChangedFile, opts RenderOpts) ([]string, error) {
	switch {
	case f.NoDiff:
		return []string{"diff suppressed by .gitattributes"}, nil
	case f.Kind == source.KindSubmodule:
		return []string{fmt.Sprintf("submodule: %s → %s", describeSHA(f.OldBlob), describeSHA(f.NewBlob))}, nil
	case f.Kind == source.KindSymlink:
		oldTarget, err := readSymlinkTarget(ctx, f, f.OldBlob, f.OldMode)
		if err != nil {
			return nil, err
		}
		newTarget, err := readSymlinkTarget(ctx, f, f.NewBlob, f.NewMode)
		if err != nil {
			return nil, err
		}
		return []string{fmt.Sprintf("symlink: %s → %s", oldTarget, newTarget)}, nil
	case f.Kind == source.KindModeOnly:
		return []string{fmt.Sprintf("mode %s → %s", f.OldMode, f.NewMode)}, nil
	case f.Kind == source.KindTypeChanged:
		head := fmt.Sprintf("type changed: %s → %s", describeMode(f.OldMode), describeMode(f.NewMode))
		if f.OldMode == source.ModeSubmodule || f.NewMode == source.ModeSubmodule {
			return []string{head}, nil
		}
		body, err := s.renderer.Render(ctx, f, opts)
		if err != nil {
			return nil, err
		}
		return append([]string{head, ""}, body...), nil
	case f.IsPureRename():
		return []string{fmt.Sprintf("renamed: %s → %s (no content changes)", f.OldPath, f.Path)}, nil
	case f.Binary:
		oldSize, err := readBlobSize(ctx, f, f.OldBlob, f.OldMode)
		if err != nil {
			return nil, err
		}
		newSize, err := readBlobSize(ctx, f, f.NewBlob, f.NewMode)
		if err != nil {
			return nil, err
		}
		return []string{fmt.Sprintf("binary file changed (%s → %s)", oldSize, newSize)}, nil
	}
	body, err := s.renderer.Render(ctx, f, opts)
	if err != nil {
		return nil, err
	}
	if len(body) == 0 {
		if opts.IgnoreSpace {
			return []string{"only whitespace changes"}, nil
		}
		return []string{"no content changes"}, nil
	}
	return body, nil
}

func truncateLines(lines []string) []string {
	if len(lines) <= MaxLines {
		return lines
	}
	more := len(lines) - MaxLines
	out := make([]string, MaxLines, MaxLines+1)
	copy(out, lines[:MaxLines])
	return append(out, fmt.Sprintf("… truncated (%d more lines)", more))
}

func describeSHA(sha string) string {
	if strings.Trim(sha, "0") == "" {
		return "(none)"
	}
	return sha
}

func describeMode(mode string) string {
	switch mode {
	case "100644":
		return "regular file"
	case "100755":
		return "executable file"
	case source.ModeSymlink:
		return "symlink"
	case source.ModeSubmodule:
		return "submodule"
	}
	return mode
}

func readSymlinkTarget(ctx context.Context, f *source.ChangedFile, sha, mode string) (string, error) {
	if !hasBlob(sha, mode) {
		return "(none)", nil
	}
	if mode != source.ModeSymlink {
		return "(" + describeMode(mode) + ")", nil
	}
	out, err := source.RunGit(ctx, f.Worktree.Dir, nil, "cat-file", "blob", sha)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func readBlobSize(ctx context.Context, f *source.ChangedFile, sha, mode string) (string, error) {
	if !hasBlob(sha, mode) {
		return "none", nil
	}
	out, err := source.RunGit(ctx, f.Worktree.Dir, nil, "cat-file", "-s", sha)
	if err != nil {
		return "", err
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return "", fmt.Errorf("parse blob size: %w", err)
	}
	return formatSize(n), nil
}

func formatSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGT"[exp])
}
