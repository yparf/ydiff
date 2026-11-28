// Command cdiff shows the changes of one Claude turn across many worktrees.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/egorparfenenko/cdiff/internal/render"
	"github.com/egorparfenenko/cdiff/internal/source"
	"github.com/egorparfenenko/cdiff/internal/ui"
)

const usage = `usage: cdiff [flags] <dir>:<before>:<after> [<dir>:<before>:<after> ...]

  dir     absolute worktree path
  before  tree-ish; empty for a new worktree
  after   tree-ish

flags:
`

func main() {
	os.Exit(run())
}

func run() int {
	flags := flag.NewFlagSet("cdiff", flag.ContinueOnError)
	flags.Usage = func() {
		fmt.Fprint(flags.Output(), usage)
		flags.PrintDefaults()
	}
	rendererSpec := flags.String("renderer", getDefaultRenderer(), "renderer: git, difft, 'files:<cmd>' or 'stdin:<cmd>'")
	hunkRegex := flags.String("hunk-regex", "", "regex that marks a hunk start in renderer output")
	ignoreSpace := flags.Bool("ignore-space", false, "ignore whitespace changes (git -w; no effect on difft)")
	if err := flags.Parse(os.Args[1:]); err != nil {
		return 2
	}

	cwd, _ := os.Getwd()
	specs, err := source.ParseArgs(flags.Args(), cwd)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cdiff:", err)
		flags.Usage()
		return 2
	}

	temp := render.NewTempDir()
	defer temp.Remove()
	renderer, err := render.NewRenderer(*rendererSpec, *hunkRegex, temp)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cdiff:", err)
		return 2
	}

	worktrees := source.Collect(context.Background(), specs)
	model := ui.NewModel(worktrees, render.NewService(renderer), *ignoreSpace)
	program := tea.NewProgram(model, tea.WithAltScreen())
	// Quit cleanly on hangup or terminate so the temp dir is removed.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGTERM)
	go func() {
		<-signals
		program.Quit()
	}()
	if _, err := program.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "cdiff:", err)
		return 1
	}
	return 0
}

func getDefaultRenderer() string {
	if _, err := exec.LookPath("difft"); err == nil {
		return "difft"
	}
	return "git"
}
