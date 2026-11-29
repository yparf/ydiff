# ycompare — spec (iteration 1)

TUI that shows the changes of one Claude turn across many worktrees. Sidebar: tree of changed files. Main pane: diff of one file. Nvim-style keys.

Stack: Go, bubbletea v1, lipgloss, charmbracelet/x/ansi.

## 1. Interface (hook → TUI)

```
ycompare [flags] <dir>:<before>:<after> [<dir>:<before>:<after> ...]
```

| Field    | Meaning |
|----------|---------|
| `dir`    | Absolute worktree path. Label = `dir` relative to `$PWD` (normally `repo/worktree`); absolute path if not under `$PWD`. |
| `before` | Tree-ish (tree or commit SHA). Empty = git empty tree (`4b825dc642cb6eb9a060e54bf8d69288fbee4904`) → new worktree. |
| `after`  | Tree-ish. Required. |

- The TUI is stateless. Arguments are the only input.
- Worktrees are diffed independently. Moves across worktrees show as `D` in one and `A` in the other.
- What the turn covers (always the last turn) is the hook's concern.

Flags:

| Flag | Default | Meaning |
|------|---------|---------|
| `--renderer` | `difft` if in `PATH`, else `git` | Built-in renderer name or template (see §4). |
| `--hunk-regex` | built-in's own | Regex that marks a hunk start in renderer output. |
| `--ignore-space` | off | Ignore whitespace changes for the whole session (see §4.2). |

## 2. Data collection

For each worktree, run these from `dir`:

1. `git diff --raw -z -M <before> <after>`: status, old/new mode, old/new blob, paths.
2. `git diff --numstat -z -M <before> <after>`: `+N −M` per file; `-` means binary.
3. `git check-attr -z linguist-generated linguist-vendored diff --stdin`: noise detection (§3.2).

Collection runs for all worktrees in parallel, before the first frame is drawn.

### Change kinds

| Kind | Detection | Main pane |
|------|-----------|-----------|
| Added / Modified / Deleted | raw status `A`/`M`/`D` | renderer; the missing side is `/dev/null` |
| Renamed | `R<score>` | renderer (old = `before:oldPath`, new = `after:path`); `R100` → `renamed: old → new (no content changes)` |
| Type change | `T` | `type changed: <old> → <new>`, then the renderer if both sides are blobs |
| Mode only | same blob, different mode | `mode 100644 → 100755` |
| Symlink | mode `120000` | `symlink: <old target> → <new target>` |
| Submodule | mode `160000` | `submodule: <old sha> → <new sha>` |
| Binary | numstat `-` | `binary file changed (<old size> → <new size>)` |

### Errors

| Case | Behavior |
|------|----------|
| `dir` missing (worktree removed) | Repo node shows `⚠` in red, no children; the diff pane shows `worktree not found: <dir>`. Not counted in the repo total. |
| SHA not found (e.g. pruned by gc) | Repo node shows `⚠` in red, no children; the diff pane shows the git error. |
| Malformed argument | Exit with code 2 and a usage message before starting the UI. |

## 3. Sidebar

### 3.1 Tree

```
* api/main               +40 −12  M
├ internal/handler/      +34 −12  M
│ ├ auth.go                +2 −2  R
│ ├ token.go                  +8  A
│ └ user.go              +30 −10  M
└ generated/ …              +12  M

* web/feat-x                +120  A
└ …

* web/gone                        ⚠
```

- Top-level node = `*` + worktree label. A blank line goes before each repo.
- Rows below a repo are drawn with compact tree guides (`├ `, `└ `, `│ `), two columns per level, in a dim color.
- Repo names are bold cyan, directory names cyan, file names in the default color. Directories and the generated group end with `/`; a collapsed one ends with `/ …`. A collapsed repo ends with ` …`.
- Directories: chains with one child each are collapsed into one node (`a/b/c`). Directories come before files; names sort alphabetically.
- Every row ends with `+N −M` and a one-column status letter (A green, M yellow, D red, R/T blue). Repo, directory and group rows show the summed `+N −M` and a summed letter: `A` if every file inside was added, `D` if every file was deleted, `M` otherwise. A new worktree therefore shows `A`.
- File row: name only; a rename shows `R`, and the old name is in the diff pane header. Binary files show no line counts.
- A missing worktree or one where git failed shows `⚠` in red in the letter column, with no children. Its error is shown in the diff pane while the cursor is on it.
- Names wider than the sidebar are cut with `…`.
- Width = 30% of the terminal, clamped to 24–60 columns.
- A fixed header row above the tree shows `12 files · 3 repos` on the left and `✓ 3/12` (viewed) on the right.

### 3.2 Noise

`.gitignore` is already applied, since ignored files never reach the snapshot trees. Tracked noise comes from the repo's `.gitattributes`:

- `linguist-generated`, `linguist-vendored` or `-diff` → the file goes into a `generated` group at the end of its worktree.
- The group is collapsed by default, and its rows are dimmed.
- `-diff` files show `diff suppressed by .gitattributes` and are not sent to the renderer.

### 3.3 Viewed marks

- `v` toggles "viewed" on the current file and moves to the next file that isn't viewed.
- Viewed files are dimmed.
- A directory or repo row whose files are all viewed is dimmed too.
- The sidebar header shows `✓ 3/12`.
- Marks exist only in memory and are lost when the window closes.

### 3.4 Filter

- `/` opens a filter prompt in the status bar.
- Matches are case-insensitive substrings of `label/path`, and the tree updates as you type.
- `enter` keeps the filter, `esc` clears it.
- Ancestors of matching files stay visible and are expanded.

## 4. Main pane

### 4.1 Layout

- Header line: `label/path` (rename: `label/old → path`), the kind, `+N −M`, and `✓` if viewed.
- Body: rendered diff lines. Each line is cut to the pane width with an ANSI-aware cut, after the horizontal offset is applied.
- Below 100 columns, the pane width is passed to the renderer as is. Falling back to a one-column (unified) layout is the renderer's job (difft does it by itself).

### 4.2 Renderer

```go
type Renderer interface {
    Render(ctx context.Context, f *ChangedFile, opts RenderOpts) ([]string, error) // ANSI lines
    IsHunkStart(plainLine string) bool
}

type RenderOpts struct {
    Width          int
    IgnoreSpace    bool
}
```

Template renderer, configured by `--renderer`:

```
--renderer 'files:difft --display side-by-side --color always --width {width} {old} {new}'
--renderer 'stdin:delta --side-by-side --width {width} --paging=never'
```

- **`files:` mode.**
  - `{old}` and `{new}` are temp files written from `git cat-file blob`.
  - They are written to `$TMPDIR/ycompare-<pid>/{old,new}/<path>` so that the real file name is kept, which difft uses to detect the language.
  - Temp files are deleted on exit.
- **`stdin:` mode.** The command gets `git diff --color=always -M [-w] <before> <after> -- <oldPath> <path>` on stdin.
- **Placeholders:** `{old}`, `{new}`, `{width}`, `{path}`.
- **Built-ins:**
  - `git`: unified `git diff --color=always`. Hunk start = `^@@`.
  - `difft`: the files template above. Hunk start = difft's `--- N/M ---` header line.
  - Templates use the `^@@` hunk regex unless one is set with `--hunk-regex`.
- **`IgnoreSpace` (`--ignore-space`):** adds `-w` to git-based renderers. difft ignores whitespace that doesn't affect the syntax tree by default, so for it the flag does nothing. When set, the diff pane header shows `ws ignored`.

### 4.3 Performance

- Rendering is asynchronous. The pane shows `rendering…` until the output arrives, and a stale result (the user has already moved on) is thrown away.
- The cache key is `(file, width, ignoreSpace)`. The cache is cleared on resize; resize waits 100 ms before re-rendering.
- After the current file renders, the next file is rendered in advance.
- Output is cut after 20 000 lines, with a notice: `… truncated (N more lines)`.
- Renderer timeout: 10 s, then the pane shows an error.

## 5. Keys

Focus: sidebar (default) or diff pane. The focused pane's header row is drawn in reverse video, like the status bar.

### Global

| Key | Action |
|-----|--------|
| `tab` | toggle focus |
| `ctrl+h` / `ctrl+l` | focus sidebar / diff pane |
| `n` / `p`, `]c` / `[c` | next / previous hunk, scrolled to the top of the pane (also the last one) |
| `N` / `P` | next / previous file (whole tree, collapsed dirs included; expands them) |
| `ctrl+d` / `ctrl+u` | scroll diff by half a page |
| `ctrl+f` / `ctrl+b` | scroll diff by a full page |
| `ctrl+e` / `ctrl+y` | scroll diff by one line |
| `v` | toggle viewed |
| `e` | open in `$EDITOR` (default `nvim`) |
| `/` | filter |
| `q`, `ctrl+c` | quit |

### Sidebar

| Key | Action |
|-----|--------|
| `j` / `k` | move cursor (diff pane follows) |
| `gg` / `G` | first / last row |
| `h` | collapse dir, or go to parent |
| `l` | expand dir; on a file, focus diff pane |
| `enter` | toggle dir or repo; on a file, focus diff pane |
| `zc` / `zo` / `za` | collapse / open / toggle |
| `zM` / `zR` | collapse all / open all |

### Diff pane

| Key | Action |
|-----|--------|
| `j` / `k` | scroll one line |
| `gg` / `G` | top / bottom |
| `h` / `l` | scroll horizontally by 8 columns |
| `0` | horizontal offset to 0 |
| `enter` | hide / show the sidebar; the diff pane takes the full width |
| `esc` | focus sidebar |

While the sidebar is hidden:

- `tab`, `ctrl+h` and `esc` show it again and focus it.
- All global keys keep working, and the hidden cursor follows `N`/`P`.
- The diff is rendered again at the new width; both widths stay in the cache.
- The diff pane header shows the viewed count (`✓ 3/12`).

## 6. Open in editor (`e`)

- Runs `$EDITOR +<line> <dir>/<path>` from `<dir>` through `tea.ExecProcess`. The TUI is suspended while the editor runs and drawn again when it exits.
- `<line>` = the first changed line in the new file, taken from the first hunk header of `git diff -U0`. For a rename the new path is used; for an added file the line is 1.
- Deleted file: the status bar shows `file deleted`.
- It opens the current working-tree file, not the `after` snapshot.

## 7. Window title

The terminal window title is set to `ycompare` on start. The shell sets its own title again after exit.

## 8. Status bar

`<filter> <pending keys> <notice>`, with short key hints on the right side when space allows. The filter prompt replaces the whole bar.

## 9. Code layout

```
main.go              arg parsing, renderer selection, program start
internal/source/     parse args, run git raw/numstat/check-attr → []Worktree, []ChangedFile
internal/tree/       build, compress, sort, flatten, filter, viewed state
internal/render/     Renderer interface, template renderer, built-ins, temp files, cache
internal/ui/         bubbletea model, keymap, sidebar view, diff view, status bar
```

## 10. Tests

- **Unit:**
  - parsing `--raw`, `--numstat` and `check-attr` output (including `-z` edge cases: spaces and newlines in paths, renames);
  - parsing arguments (empty `before`, label outside `$PWD`);
  - tree building and directory compression;
  - filter and viewed state;
  - key sequences (`gg`, `]c`, `zM`).
- **Integration:** a temp git repo with fixtures for each change kind in §2, checking the tree that is built and the git renderer's output.
- Tests follow the `go-test-conventions` skill.

## 11. Out of scope (iteration 1)

Config file, switching between engine presets, themes, reverting files, feedback to Claude, saved viewed marks, a native side-by-side renderer, copy detection (`-C`).
