# treetop

A terminal dashboard for git worktrees and branches: one screen with every branch and worktree in a repository (ahead/behind, dirty or clean, last commit, pull request and CI status) plus quick actions. Go + Bubble Tea; PR data comes from the `gh` CLI. See `README.md` for features and keys.

## Why

Worktrees make parallel work easy and cleanup hard: branches pile up, worktrees go stale, and nobody remembers which ones have open PRs. treetop answers "what's the state of everything?" at a glance and makes the cleanup safe. It's also a public portfolio project, so it should demo well as a GIF.

## Workflow

- Linear is the task tracker and scratchpad: the **treetop** project in team `MAT`. Pick up the next issue in the active milestone. Record notes and decisions as issue comments.
- Keep each change small enough to ship in a day. A steady daily commit history is a project goal.
- Work one ticket at a time. For each ticket:
  1. Move the Linear issue to In Progress.
  2. Implement it with tests, then run `make check` (gofmt, `go vet`, `go test -race`, build).
  3. Run `/simplify` on the changes, then re-run the checks.
  4. Run `/code-review` in a fresh subagent, never in the session that wrote the code, so the reviewer isn't biased by the author's reasoning. Give it only the diff, the Linear ticket's description, and this file. Fix real findings, note dismissed ones with a reason, and re-run the checks.
  5. Commit locally. Start the message with the issue key: `MAT-200: show stash count per worktree`. Don't push.
  6. Hand off for review: the `hunk show` command, a summary of the changes, the review findings, and how to verify (usually: run it against `scripts/demo-repo.sh`).
  7. Push only after the user approves, confirm CI passes, then mark the Linear issue Done.
- The user may edit files during review. Treat those edits as intentional, never discard them, and fold them in before pushing.
- CI (`.github/workflows/ci.yml`) runs `make fmt-check`, `make lint`, `make test`, and `make build` on every push and PR, plus vet, tests and build on Windows.
- Tests live next to the code they cover as `*_test.go`.

### Releases

The user pushes release tags; agents never create or push them. A `v*` tag runs `.github/workflows/release.yml`, which checks, builds and publishes with GoReleaser (`.goreleaser.yaml`). Commit subjects become the changelog. A full release also updates the cask in `mbrown3321/homebrew-tap`, with a fine-grained token (Contents: read and write, that repository only) that the user keeps in the `HOMEBREW_TAP_TOKEN` secret. Without a working one, no release is published, pre-releases included.

1. Check that `main` is pushed and CI passed. After changing `.goreleaser.yaml` or anything platform-specific, dry-run it: `goreleaser release --snapshot --clean` (writes to `dist/`, publishes nothing).
2. Tag it with a semantic version: `git tag -a v0.1.0 -m v0.1.0`. A suffix like `v0.2.0-rc.1` makes a pre-release.
3. Push the tag: `git push origin v0.1.0`.
4. Check the Release run and that a downloaded binary's `treetop --version` reports the tag. For a full release, also check `brew install mbrown3321/tap/treetop`. If the run fails, fix it on `main` and tag the next patch version: the Go module proxy may already have cached the old tag, so never move one.

### Hooks (`.claude/settings.json`)

- `guard-git.sh` (PreToolUse, Bash): `git commit` runs `make check` first and is blocked if it fails. The check runs in the repository being committed to (the session's cwd, followed through any `cd <dir>` before the commit and `git -C <dir>`; a target the hook can't resolve, like a shell variable, blocks the commit), so commits in agent worktrees under `.claude/worktrees/` are checked too. The checks cover the whole working tree, unstaged changes included. `git push` always asks the user.
- `session-context.sh` (SessionStart): reports unpushed commits (awaiting review) and uncommitted changes.

## Testing against repositories

- Never run treetop's actions against the user's real repositories without asking. Build a throwaway one with `scripts/demo-repo.sh <dir>` (in the scratchpad); it has branches in every state the UI shows.
- Drive the TUI in tmux on a private socket (`tmux -L treetop-test`) and read it with `capture-pane -p`. Send keys with a short sleep after `Escape`: one followed quickly by a key arrives as `Alt+key` (and `esc` in the list quits). Bubble Tea v2 delivers typed text one key per character, so a burst of keys is fine.
- PR status needs a GitHub remote. To test it without touching a real repo, clone one into the scratchpad and create local branches for its PR heads (`git fetch origin pull/<n>/head:<branch>`).

## Conventions

- Layout: `main.go` (flags), `internal/git` (reads state and runs actions with plain `git`), `internal/gh` (PRs via `gh pr list --json`), `internal/proc` (what every subprocess shares: no terminal prompts, the editor command), `internal/ui` (Bubble Tea model, view, styles). The UI never shells out directly; it calls `internal/git` / `internal/gh` from `tea.Cmd`s so the screen never blocks.
- Every destructive action (removing a worktree, deleting or pruning branches) asks for confirmation in the UI. Force variants (`--force`, `-D`) are never the default: they need their own explicit yes that says what will be lost.
- Text from git, gh and remotes is untrusted: anyone who can push can put terminal escape sequences in a subject, branch name or PR title. Keep it exact in the data (git commands take names and paths back) and pass it through `ui.Display` wherever it is drawn (`displayMessage` for multi-line errors), which writes control and invisible characters out (`\x1b`, `\u202e`) instead of sending them. The `safe` filter on the whole screen is only a backstop.
- PRs match local branches by head branch name; PRs from forks are ignored so they can't mark an unrelated local branch as merged.
- `enter` prints the chosen worktree path; with `--cd` the UI draws on stderr so a shell function can `cd "$(treetop --cd)"`.
- Format with `gofmt` (`make fmt`). `.editorconfig` sets up editors to match.
