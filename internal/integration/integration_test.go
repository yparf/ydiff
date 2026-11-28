// Package integration tests data collection, tree building and the git
// renderer against a real temp git repo.
package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/egorparfenenko/cdiff/internal/render"
	"github.com/egorparfenenko/cdiff/internal/source"
	"github.com/egorparfenenko/cdiff/internal/tree"
)

type fixture struct {
	dir    string
	before string
	after  string
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, dir, name, content string, mode os.FileMode) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
}

func replaceSymlink(t *testing.T, dir, name, target string) {
	t.Helper()
	p := filepath.Join(dir, name)
	_ = os.Remove(p)
	if err := os.Symlink(target, p); err != nil {
		t.Fatal(err)
	}
}

func numberLines(prefix string, n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		b.WriteString(prefix)
		b.WriteString(strings.Repeat("x", i))
		b.WriteByte('\n')
	}
	return b.String()
}

// buildFixture makes a repo with two commits whose diff holds one file of
// every change kind.
func buildFixture(t *testing.T) fixture {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	writeFile(t, dir, ".gitattributes", "gen/** linguist-generated\n*.dat -diff\n", 0o644)
	writeFile(t, dir, "mod.go", "package a\n\nfunc A() {}\n", 0o644)
	writeFile(t, dir, "del.txt", "gone\n", 0o644)
	writeFile(t, dir, "login.go", numberLines("login ", 20), 0o644)
	writeFile(t, dir, "same.txt", numberLines("same ", 10), 0o644)
	writeFile(t, dir, "script.sh", "echo hi\n", 0o644)
	writeFile(t, dir, "typechg", "plain\n", 0o644)
	writeFile(t, dir, "img.bin", "\x00\x01\x02", 0o644)
	writeFile(t, dir, "gen/a.pb.go", "package gen\n", 0o644)
	writeFile(t, dir, "blob.dat", "one\n", 0o644)
	writeFile(t, dir, "my dir/sp ace.txt", "a\n", 0o644)
	replaceSymlink(t, dir, "link", "target-a")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "update-index", "--add", "--cacheinfo", "160000,1111111111111111111111111111111111111111,sub")
	runGit(t, dir, "commit", "-q", "-m", "before")
	before := runGit(t, dir, "rev-parse", "HEAD")

	writeFile(t, dir, "mod.go", "package a\n\nfunc A() { changed() }\n\nfunc B() {}\n", 0o644)
	_ = os.Remove(filepath.Join(dir, "del.txt"))
	_ = os.Remove(filepath.Join(dir, "login.go"))
	writeFile(t, dir, "auth.go", strings.Replace(numberLines("login ", 20), "login xx\n", "auth xx\n", 1), 0o644)
	_ = os.Remove(filepath.Join(dir, "same.txt"))
	writeFile(t, dir, "moved/same.txt", numberLines("same ", 10), 0o644)
	writeFile(t, dir, "script.sh", "echo hi\n", 0o755)
	replaceSymlink(t, dir, "typechg", "plain-target")
	writeFile(t, dir, "img.bin", "\x00\x01\x02\x03\x04", 0o644)
	writeFile(t, dir, "gen/a.pb.go", "package gen\n\nvar X = 1\n", 0o644)
	writeFile(t, dir, "blob.dat", "two\n", 0o644)
	writeFile(t, dir, "my dir/sp ace.txt", "a\nb\n", 0o644)
	writeFile(t, dir, "new.go", "package a\n", 0o644)
	replaceSymlink(t, dir, "link", "target-b")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "update-index", "--add", "--cacheinfo", "160000,2222222222222222222222222222222222222222,sub")
	runGit(t, dir, "commit", "-q", "-m", "after")
	after := runGit(t, dir, "rev-parse", "HEAD")

	return fixture{dir: dir, before: before, after: after}
}

func collectFixture(t *testing.T, fx fixture) *source.Worktree {
	t.Helper()
	wts := source.Collect(t.Context(), []source.Spec{{Dir: fx.dir, Label: "repo/wt", Before: fx.before, After: fx.after}})
	if wts[0].Err != nil {
		t.Fatal(wts[0].Err)
	}
	return wts[0]
}

func findFile(t *testing.T, wt *source.Worktree, path string) *source.ChangedFile {
	t.Helper()
	for _, f := range wt.Files {
		if f.Path == path {
			return f
		}
	}
	t.Fatalf("file %q not collected", path)
	return nil
}

func TestCollect(t *testing.T) {
	fx := buildFixture(t)

	t.Run("detects every change kind", func(t *testing.T) {
		// Arrange
		want := map[string]source.Kind{
			"mod.go":            source.KindModified,
			"new.go":            source.KindAdded,
			"del.txt":           source.KindDeleted,
			"auth.go":           source.KindRenamed,
			"moved/same.txt":    source.KindRenamed,
			"script.sh":         source.KindModeOnly,
			"typechg":           source.KindTypeChanged,
			"link":              source.KindSymlink,
			"sub":               source.KindSubmodule,
			"img.bin":           source.KindBinary,
			"gen/a.pb.go":       source.KindModified,
			"blob.dat":          source.KindBinary, // -diff makes git treat it as binary
			"my dir/sp ace.txt": source.KindModified,
		}

		// Act
		wt := collectFixture(t, fx)

		// Assert
		if len(wt.Files) != len(want) {
			t.Errorf("got %d files, want %d", len(wt.Files), len(want))
		}
		for path, kind := range want {
			if got := findFile(t, wt, path).Kind; got != kind {
				t.Errorf("%s: got kind %v, want %v", path, got, kind)
			}
		}
	})

	t.Run("reads line counts and rename sources", func(t *testing.T) {
		// Arrange
		wt := collectFixture(t, fx)

		// Act
		mod, auth, same := findFile(t, wt, "mod.go"), findFile(t, wt, "auth.go"), findFile(t, wt, "moved/same.txt")

		// Assert
		if mod.Added != 3 || mod.Deleted != 1 {
			t.Errorf("mod.go: got +%d -%d, want +3 -1", mod.Added, mod.Deleted)
		}
		if auth.OldPath != "login.go" || auth.IsPureRename() {
			t.Errorf("auth.go: got old %q pure=%v", auth.OldPath, auth.IsPureRename())
		}
		if same.OldPath != "same.txt" || !same.IsPureRename() {
			t.Errorf("same.txt: got old %q pure=%v", same.OldPath, same.IsPureRename())
		}
	})

	t.Run("marks generated and no diff files as noise", func(t *testing.T) {
		// Arrange
		wt := collectFixture(t, fx)

		// Act
		gen, dat, mod := findFile(t, wt, "gen/a.pb.go"), findFile(t, wt, "blob.dat"), findFile(t, wt, "mod.go")

		// Assert
		if !gen.Noise || gen.NoDiff {
			t.Errorf("gen/a.pb.go: got noise=%v nodiff=%v", gen.Noise, gen.NoDiff)
		}
		if !dat.Noise || !dat.NoDiff {
			t.Errorf("blob.dat: got noise=%v nodiff=%v", dat.Noise, dat.NoDiff)
		}
		if mod.Noise {
			t.Error("mod.go: got noise")
		}
	})

	t.Run("lists every file as added for a new worktree", func(t *testing.T) {
		// Arrange
		spec := source.Spec{Dir: fx.dir, Label: "repo/wt", Before: source.EmptyTree, After: fx.before, IsNew: true}

		// Act
		wts := source.Collect(t.Context(), []source.Spec{spec})

		// Assert
		if wts[0].Err != nil {
			t.Fatal(wts[0].Err)
		}
		for _, f := range wts[0].Files {
			if f.Status != 'A' {
				t.Errorf("%s: got status %c, want A", f.Path, f.Status)
			}
		}
	})

	t.Run("stores the git error for an unknown sha", func(t *testing.T) {
		// Arrange
		spec := source.Spec{Dir: fx.dir, Label: "repo/wt", Before: "deadbeef", After: fx.after}

		// Act
		wts := source.Collect(t.Context(), []source.Spec{spec})

		// Assert
		if wts[0].Err == nil || wts[0].Missing {
			t.Fatalf("got err=%v missing=%v", wts[0].Err, wts[0].Missing)
		}
	})

	t.Run("marks a removed worktree as missing", func(t *testing.T) {
		// Arrange
		spec := source.Spec{Dir: filepath.Join(fx.dir, "nope"), Label: "repo/gone", Before: fx.before, After: fx.after}

		// Act
		wts := source.Collect(t.Context(), []source.Spec{spec})

		// Assert
		if !wts[0].Missing {
			t.Fatal("expected the worktree to be missing")
		}
	})
}

func TestBuildFromRepo(t *testing.T) {
	t.Run("groups noise files and compresses directories", func(t *testing.T) {
		// Arrange
		wt := collectFixture(t, buildFixture(t))

		// Act
		roots := tree.Build([]*source.Worktree{wt})

		// Assert
		children := roots[0].Children
		group := children[len(children)-1]
		if group.Kind != tree.NodeGroup || tree.CountFiles(group) != 2 {
			t.Fatalf("got last child %q with %d files, want a group of 2", group.Name, tree.CountFiles(group))
		}
		var names []string
		for _, c := range children[:len(children)-1] {
			names = append(names, c.Name)
		}
		want := "moved,my dir,auth.go,del.txt,img.bin,link,mod.go,new.go,script.sh,sub,typechg"
		if got := strings.Join(names, ","); got != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})
}

func TestService(t *testing.T) {
	fx := buildFixture(t)
	wt := collectFixture(t, fx)
	gitRenderer, err := render.NewRenderer("git", "", render.NewTempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := render.NewService(gitRenderer)

	renderPlain := func(t *testing.T, path string, ignoreSpace bool) []string {
		t.Helper()
		lines, err := svc.Render(t.Context(), render.CacheKey{File: findFile(t, wt, path), Width: 80, IgnoreSpace: ignoreSpace})
		if err != nil {
			t.Fatal(err)
		}
		plain := make([]string, len(lines))
		for i, l := range lines {
			plain[i] = ansi.Strip(l)
		}
		return plain
	}

	t.Run("renders a unified diff with git", func(t *testing.T) {
		// Arrange
		path := "mod.go"

		// Act
		lines := renderPlain(t, path, false)

		// Assert
		text := strings.Join(lines, "\n")
		if !strings.Contains(text, "+func A() { changed() }") || !strings.Contains(text, "-func A() {}") {
			t.Fatalf("got:\n%s", text)
		}
		hunks := 0
		for _, l := range lines {
			if gitRenderer.IsHunkStart(l) {
				hunks++
			}
		}
		if hunks != 1 {
			t.Fatalf("got %d hunks, want 1", hunks)
		}
		if !strings.HasPrefix(lines[0], "── line 1 ") || strings.Contains(text, "diff --git") {
			t.Fatalf("got first line %q, want a separator and no file header", lines[0])
		}
	})

	t.Run("renders a changed rename without git headers", func(t *testing.T) {
		// Arrange
		path := "auth.go"

		// Act
		lines := renderPlain(t, path, false)

		// Assert
		text := strings.Join(lines, "\n")
		if strings.Contains(text, "rename from") || !strings.Contains(text, "+auth xx") {
			t.Fatalf("got:\n%s", text)
		}
	})

	t.Run("describes changes that need no renderer", func(t *testing.T) {
		// Arrange
		want := map[string]string{
			"moved/same.txt": "renamed: same.txt → moved/same.txt (no content changes)",
			"script.sh":      "mode 100644 → 100755",
			"link":           "symlink: target-a → target-b",
			"sub":            "submodule: 1111111111111111111111111111111111111111 → 2222222222222222222222222222222222222222",
			"img.bin":        "binary file changed (3 B → 5 B)",
			"blob.dat":       "diff suppressed by .gitattributes",
			"typechg":        "type changed: regular file → symlink",
		}

		for path, line := range want {
			// Act
			lines := renderPlain(t, path, false)

			// Assert
			if len(lines) == 0 || lines[0] != line {
				t.Errorf("%s: got %q, want first line %q", path, lines, line)
			}
		}
	})
}

func TestTemplateRenderer(t *testing.T) {
	fx := buildFixture(t)
	wt := collectFixture(t, fx)

	t.Run("passes both sides as files with their real names", func(t *testing.T) {
		// Arrange
		temp := render.NewTempDir()
		defer temp.Remove()
		r, err := render.NewRenderer("files:echo {old} {new} {width}", "", temp)
		if err != nil {
			t.Fatal(err)
		}

		// Act
		lines, err := r.Render(t.Context(), findFile(t, wt, "auth.go"), render.RenderOpts{Width: 99})

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		if len(lines) != 1 || lines[0] != "login.go auth.go 99" {
			t.Fatalf("got %q", lines)
		}
	})

	t.Run("passes dev null for the missing side", func(t *testing.T) {
		// Arrange
		temp := render.NewTempDir()
		defer temp.Remove()
		r, err := render.NewRenderer("files:echo {old} {new}", "", temp)
		if err != nil {
			t.Fatal(err)
		}

		// Act
		lines, err := r.Render(t.Context(), findFile(t, wt, "new.go"), render.RenderOpts{Width: 80})

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		if len(lines) != 1 || lines[0] != "/dev/null new.go" {
			t.Fatalf("got %q", lines)
		}
	})

	t.Run("pipes the git diff to a stdin command", func(t *testing.T) {
		// Arrange
		r, err := render.NewRenderer("stdin:grep -c 'func B'", "", render.NewTempDir())
		if err != nil {
			t.Fatal(err)
		}

		// Act
		lines, err := r.Render(t.Context(), findFile(t, wt, "mod.go"), render.RenderOpts{Width: 80})

		// Assert
		if err != nil {
			t.Fatal(err)
		}
		if len(lines) != 1 || lines[0] != "1" {
			t.Fatalf("got %q", lines)
		}
	})
}
