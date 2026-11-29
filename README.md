# ycompare

![screenshot](./screenshot.png)

Running your agent across many repos? Reviewing its changes means running `git diff` in each one.

ycompare puts every change in a single view. Pass `[<repo>:<before>:<after> ...]` and it runs `git diff` in each repo and shows the results with a sidebar.

Best used as an end-of-turn hook: snapshot your repos before the prompt, then let a stop hook run ycompare to show what changed.

Navigation is nvim-like. Press `?` for keybindings.

Install: `go install github.com/yparf/ycompare@latest`
