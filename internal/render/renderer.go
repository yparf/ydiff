// Package render turns a changed file into ANSI lines for the main pane.
package render

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/egorparfenenko/cdiff/internal/source"
)

// Renderer renders the diff of one file. Implementations must be safe for
// concurrent use.
type Renderer interface {
	Render(ctx context.Context, f *source.ChangedFile, opts RenderOpts) ([]string, error) // ANSI lines
	IsHunkStart(plainLine string) bool
}

type RenderOpts struct {
	Width       int
	IgnoreSpace bool
}

const (
	difftTemplate  = "files:difft --display side-by-side --color always --width {width} {old} {new}"
	difftHunkRegex = `^.+ --- \d+/\d+ --- `
	gitHunkRegex   = `^@@`
)

// rewriteFunc rewrites renderer output before it is shown.
type rewriteFunc func(lines []string, width int) []string

// NewRenderer resolves a --renderer value: a built-in name ("git", "difft")
// or a "files:" or "stdin:" template. An empty hunkRegex keeps the default.
//
// Built-ins replace their headers with separator lines. A custom hunkRegex
// turns that off, since the regex is written against the raw output.
func NewRenderer(spec, hunkRegex string, temp *TempDir) (Renderer, error) {
	switch spec {
	case "git":
		re, rewrite, err := compileBuiltinHunkRegex(hunkRegex, rewriteGitHeaders)
		if err != nil {
			return nil, err
		}
		return &GitRenderer{hunk: re, rewrite: rewrite}, nil
	case "difft":
		re, rewrite, err := compileBuiltinHunkRegex(hunkRegex, rewriteDifftHeaders)
		if err != nil {
			return nil, err
		}
		return &TemplateRenderer{mode: modeFiles, command: strings.TrimPrefix(difftTemplate, "files:"), hunk: re, rewrite: rewrite, temp: temp}, nil
	}
	re, err := compileHunkRegex(hunkRegex, gitHunkRegex)
	if err != nil {
		return nil, err
	}
	if cmd, ok := strings.CutPrefix(spec, "files:"); ok && cmd != "" {
		return &TemplateRenderer{mode: modeFiles, command: cmd, hunk: re, temp: temp}, nil
	}
	if cmd, ok := strings.CutPrefix(spec, "stdin:"); ok && cmd != "" {
		return &TemplateRenderer{mode: modeStdin, command: cmd, hunk: re, temp: temp}, nil
	}
	return nil, fmt.Errorf("unknown renderer %q: want git, difft, files:<cmd> or stdin:<cmd>", spec)
}

func compileBuiltinHunkRegex(custom string, rewrite rewriteFunc) (*regexp.Regexp, rewriteFunc, error) {
	if custom != "" {
		re, err := compileHunkRegex(custom, "")
		return re, nil, err
	}
	return regexp.MustCompile(separatorRegex), rewrite, nil
}

func compileHunkRegex(custom, fallback string) (*regexp.Regexp, error) {
	if custom == "" {
		custom = fallback
	}
	re, err := regexp.Compile(custom)
	if err != nil {
		return nil, fmt.Errorf("invalid hunk regex: %w", err)
	}
	return re, nil
}

// GitRenderer shows the unified `git diff --color=always` output.
type GitRenderer struct {
	hunk    *regexp.Regexp
	rewrite rewriteFunc
}

func (r *GitRenderer) Render(ctx context.Context, f *source.ChangedFile, opts RenderOpts) ([]string, error) {
	cmd := exec.CommandContext(ctx, "git", buildGitDiffArgs(f, opts.IgnoreSpace)...)
	cmd.Dir = f.Worktree.Dir
	out, err := runCommand(ctx, cmd)
	if err != nil {
		return nil, err
	}
	return applyRewrite(r.rewrite, splitLines(out), opts.Width), nil
}

func (r *GitRenderer) IsHunkStart(plainLine string) bool {
	return r.hunk.MatchString(plainLine)
}

type templateMode int

const (
	modeFiles templateMode = iota
	modeStdin
)

// TemplateRenderer runs a user command. In files mode it gets both sides as
// temp files; in stdin mode it gets the git diff on stdin.
type TemplateRenderer struct {
	mode    templateMode
	command string
	hunk    *regexp.Regexp
	rewrite rewriteFunc
	temp    *TempDir
}

func (r *TemplateRenderer) Render(ctx context.Context, f *source.ChangedFile, opts RenderOpts) ([]string, error) {
	if r.mode == modeStdin {
		return r.renderStdin(ctx, f, opts)
	}
	return r.renderFiles(ctx, f, opts)
}

func (r *TemplateRenderer) IsHunkStart(plainLine string) bool {
	return r.hunk.MatchString(plainLine)
}

func (r *TemplateRenderer) renderStdin(ctx context.Context, f *source.ChangedFile, opts RenderOpts) ([]string, error) {
	gitCmd := exec.CommandContext(ctx, "git", buildGitDiffArgs(f, opts.IgnoreSpace)...)
	gitCmd.Dir = f.Worktree.Dir
	diff, err := runCommand(ctx, gitCmd)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "sh", "-c", expandTemplate(r.command, map[string]string{
		"width": strconv.Itoa(opts.Width),
		"path":  f.Path,
		"old":   f.OldPath,
		"new":   f.Path,
	}))
	cmd.Dir = f.Worktree.Dir
	cmd.Stdin = bytes.NewReader(diff)
	out, err := runCommand(ctx, cmd)
	if err != nil {
		return nil, err
	}
	return splitLines(out), nil
}

func (r *TemplateRenderer) renderFiles(ctx context.Context, f *source.ChangedFile, opts RenderOpts) ([]string, error) {
	sides, err := r.temp.WriteSides(ctx, f)
	if err != nil {
		return nil, err
	}
	defer sides.Remove()
	cmd := exec.CommandContext(ctx, "sh", "-c", expandTemplate(r.command, map[string]string{
		"width": strconv.Itoa(opts.Width),
		"path":  f.Path,
		"old":   sides.Old,
		"new":   sides.New,
	}))
	cmd.Dir = f.Worktree.Dir
	out, err := runCommand(ctx, cmd)
	if err != nil {
		return nil, err
	}
	// Hide the temp dir from headers that print the full path, such as
	// difft's header for an added or deleted file.
	out = bytes.ReplaceAll(out, []byte(sides.Dir+"/old/"), nil)
	out = bytes.ReplaceAll(out, []byte(sides.Dir+"/new/"), nil)
	return applyRewrite(r.rewrite, splitLines(out), opts.Width), nil
}

func applyRewrite(rewrite rewriteFunc, lines []string, width int) []string {
	if rewrite == nil {
		return lines
	}
	return rewrite(lines, width)
}

func buildGitDiffArgs(f *source.ChangedFile, ignoreSpace bool) []string {
	args := []string{"diff", "--color=always", "-M"}
	if ignoreSpace {
		args = append(args, "-w")
	}
	args = append(args, f.Worktree.Before, f.Worktree.After, "--", f.OldPath)
	if f.Path != f.OldPath {
		args = append(args, f.Path)
	}
	return args
}

var placeholderRe = regexp.MustCompile(`\{(old|new|width|path)\}`)

// expandTemplate replaces placeholders with shell-quoted values.
func expandTemplate(tmpl string, values map[string]string) string {
	return placeholderRe.ReplaceAllStringFunc(tmpl, func(m string) string {
		return quoteShell(values[m[1:len(m)-1]])
	})
}

func quoteShell(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-+") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func runCommand(ctx context.Context, cmd *exec.Cmd) ([]byte, error) {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	if ctxErr := context.Cause(ctx); ctxErr != nil {
		return nil, ctxErr
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if msg, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n"); msg != "" {
			return nil, fmt.Errorf("%s: %s", cmd.Args[0], msg)
		}
	}
	return nil, fmt.Errorf("%s: %w", cmd.Args[0], err)
}

func splitLines(out []byte) []string {
	s := strings.TrimSuffix(string(out), "\n")
	if s == "" {
		return nil
	}
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = expandTabs(strings.TrimSuffix(l, "\r"))
	}
	return lines
}
