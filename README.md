# ycompare

![screenshot](./screenshot.png)

If your repositories are structured as `<organization>/<repository>/<worktree>`, you might run your agent in `<organization>/` so it can work across many repositories simultaneously. But then it's painful to track the changes, because you have to go into each repo and run `git diff`.

This tool collects all changes into a single view. You pass `[<repo>:<before>:<after> ...]`, and it runs `git diff` inside each repo and renders the results with a sidebar.

It's designed to be opened by the agent at the end of its turn. To set that up, you need a pre-prompt hook and a stop hook. The first takes a snapshot of your repositories via git. The second compares against that snapshot and invokes ycompare, so you can see what changed since the last prompt.

Navigation is nvim-like. Press `?` inside the app to see all keybindings.

To install:

```sh
go install github.com/yparf/ycompare@latest
```
