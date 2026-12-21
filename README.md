# treetop

**`top` for your git worktrees.** One screen that shows every branch and worktree
in a repository — ahead/behind its upstream, dirty or clean, last commit, and its
pull request with CI status — plus the actions you reach for every day.

```
 treetop  acme  default main  8 branches · 5 worktrees                          ● gh
───────────────────────────────────────────────────────────────────────────────────────
  BRANCH               WORKTREE     ↑↓     STATE   AGE  LAST COMMIT          PR
▸ main *               acme         =      clean   2h   fix ci cache         —
  feat/login           acme-login   ↑2     ●2 mod  5m   login tests          #42 open ✓
  spike/cache          acme-cache   ↓1     clean   2w   try redis            #37 draft
  (detached 1564f7a)   acme-bisect         clean   2w   add readme           —
  docs/api             —            local  —       1d   draft api docs       —
  fix/typo             —            local  —       3d   typo in readme       #39 merged
  old/experiment       —            gone   —       3mo  wip                  —
───────────────────────────────────────────────────────────────────────────────────────
path     ~/code/acme  (main worktree)
upstream origin/main
commit   7bb88df fix ci cache — Demo, 2h ago
↑↓ move · / filter · enter cd · e edit · n new · d rm wt · D del branch · p prune · o PR
```

## Install

Requires git. The [GitHub CLI](https://cli.github.com) (`gh`) is
optional: with it, treetop shows pull request status; without it, the PR column
stays empty.

With Go 1.26+:

```bash
go install github.com/mbrown3321/treetop@latest
```

Or download a binary for macOS, Linux or Windows (amd64 and arm64) from the
[releases page](https://github.com/mbrown3321/treetop/releases) and put it on your
`PATH`. The binaries aren't signed, so macOS blocks one downloaded with a browser
until you run `xattr -d com.apple.quarantine treetop`.
The Windows build is untested so far: set `EDITOR` to a program without spaces in its
path for `e` to work.

Or from a checkout:

```bash
go build -o treetop . && ./treetop
```

## Usage

Run `treetop` anywhere inside a repository (or `treetop -C path/to/repo`).

### Jump to a worktree with `enter`

A program can't change its parent shell's directory, so `enter` quits and prints
the selected worktree's path. Add this to `~/.zshrc` or `~/.bashrc` to `cd` there:

```bash
tt() { local d; d=$(treetop --cd "$@") && cd "$d"; }
```

With `--cd` the UI draws on stderr and only the chosen path goes to stdout; if you
quit without choosing, nothing happens.

### Keys

| Key | Action |
| --- | --- |
| `↑`/`k`, `↓`/`j`, `g`, `G` | move |
| `/` | filter branches by name (`esc` clears) |
| `enter` | quit and print the worktree path (see `tt` above) |
| `e` | open `$VISUAL` / `$EDITOR` (default `vi`) in the worktree. Like git, treetop runs it through the shell, so arguments work: with `code -w` treetop waits until you close the window, with plain `code` it comes straight back |
| `n` | new worktree — for an existing branch, or a new branch from the default branch. It goes next to the main worktree as `<repo>-<branch>` |
| `d` | remove the worktree (asks first; warns when uncommitted changes would be lost) or prune a stale one whose folder is gone |
| `D` | delete the branch (asks first; an unmerged branch needs a second, explicit yes for `-D`) |
| `p` | prune branches without a worktree that are merged into the default branch, or whose PR was merged (squash merges included) — shows the list and asks first |
| `o` | open the branch's pull request in the browser |
| `r` / `f` | refresh / `git fetch --all --prune`. git can't ask for a password or SSH host key while treetop owns the screen, so a remote that needs one fails with the error in the status line: fetch it once in a shell first |
| `?` | help · `q` quit |

### Columns

- **↑↓** — commits ahead/behind the upstream; `=` in sync, `local` no upstream, `gone` upstream deleted on the remote.
- **STATE** — `clean`, `●N mod` (uncommitted paths), or `missing` (worktree folder deleted).
- **PR** — newest PR for the branch (an open one wins): `open`, `draft`, `merged`, `closed`, with checks `✓` passing, `✗` failing, `•` pending.

treetop never deletes anything without a confirmation in the UI, and never force-deletes without saying so.

## Try it on a demo repository

```bash
scripts/demo-repo.sh /tmp/treetop-demo
cd /tmp/treetop-demo/acme && treetop
```

The script builds a throwaway repository with a local "remote" and branches in
every state: ahead, behind, gone, merged, dirty worktree, detached worktree and a
stale worktree. `docs/demo.tape` records the README GIF with [VHS](https://github.com/charmbracelet/vhs).

## How it works

Plain `git` commands (`worktree list --porcelain`, `for-each-ref`, `status
--porcelain`) gather the state, worktrees in parallel; `gh pr list --json` runs at
the same time so the table appears before PR data arrives. Built with
[Bubble Tea](https://github.com/charmbracelet/bubbletea),
[Bubbles](https://github.com/charmbracelet/bubbles) and
[Lip Gloss](https://github.com/charmbracelet/lipgloss) v2; colors follow the
terminal's light or dark background.

```bash
make check   # gofmt, go vet, go test -race, build (same as CI)
```

## Roadmap

- Stash count, CI check details, live refresh on file changes
- Config file: colors, sort order, hidden branches, worktree location template
- Multi-repo mode
- Homebrew tap

## License

MIT
