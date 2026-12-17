# repotui

A terminal UI for keeping an eye on a folder full of git repos. See every repo's current branch, whether it's ahead or behind, and whether it has uncommitted changes, all on one screen. Switch branches, pull, fetch and stash without `cd`-ing around.

![repotui overview](docs/screenshots/overview.png)

## Features

- **One view of every repo** in a folder, plus any others you list in a `.repotui.conf`: branch, ahead/behind its upstream, number of changed files and when it was last committed to. Sort by name or by last commit.
- **Live**: re-reads every repo every 3 seconds, so changes made in your editor or another terminal show up on their own.
- **Switch branches** from a filterable picker that includes branches that only exist on the remote.
- **Pull, fetch, stash and jump to master/main** for one repo or all of them at once.
- **Diff view**: a sidebar of a repo's changed files next to the selected one's diff, in GitHub's dark or light colours. Stage files and commit them, or open one in your editor at the line you're reading.
- **Search** repos by name or branch, vi-style, and run the "all" actions on just the matches.
- **Activity panel** with the result of each action, including git's own error message when something fails. Each result also shows on its repo's row for a few seconds.
- **Remembers** your theme, layout, file list width, sort order and the repo you had selected.

## Install

Requires Go 1.27+ and git.

```bash
go install github.com/SandroK0/repotui@latest
```

Or build from source:

```bash
git clone https://github.com/SandroK0/repotui.git
cd repotui
go build -o repotui .
```

## Usage

```bash
repotui ~/code
```

Pass the folder that contains your repos, or run it with no argument from inside that folder. repotui lists every direct subfolder that is a git repo.

You can also run it from anywhere inside a single repo to open just that one. If that repo's top folder has other repos directly inside it, they're listed too.

### Repos in other places

If some of your repos live somewhere else, list them in a `.repotui.conf` file in the folder you run repotui from:

```
# repos that live outside this folder
~/code/my-sdk
client = ~/some/other/place/api-client
../tools/cli
```

- One repo per line. Add `name =` in front to show it under a different name; otherwise the folder name is used.
- `~` means your home folder, and relative paths are relative to the folder the config is in.
- Blank lines and lines starting with `#` are ignored.
- These repos are listed together with the ones found in the folder, sorted by name. A path that doesn't exist or isn't a git repo shows up in red instead of being skipped.

### Keys

| Key | Action |
| --- | --- |
| `↑` `↓` / `j` `k` | Move between repos |
| `/` | Search repos by name or branch |
| `esc` | Clear the search |
| `enter` / `b` | Open the branch picker for the selected repo |
| `p` / `P` | Pull the selected repo / all repos |
| `f` / `F` | Fetch the selected repo / all repos |
| `m` / `M` | Switch to master or main in the selected repo / all repos |
| `s` / `S` | Stash changes in the selected repo / all repos with changes |
| `z` | Open the selected repo's stashes |
| `n` | Create a new branch in the selected repo |
| `d` | Open the diff view for the selected repo |
| `y` | Copy the selected repo's branch name |
| `o` | Sort by name or by last commit |
| `r` | Refresh now |
| `?` | Show every key |
| `q` | Quit |

While a search is active, the "all" keys (`P`, `F`, `M`, `S`) only act on the repos that match.

A detached HEAD shows the commit it's on, and a merge, rebase, cherry-pick, revert or bisect left half done is named next to the branch. Files with merge conflicts are counted in red.

### Switching branches

![Branch picker](docs/screenshots/branches.png)

Type to filter, `↑` `↓` to move, `enter` to check out. Branches that only exist on the remote are tagged `remote`; checking one out creates a local branch that tracks it.

### Reading diffs

![Diff view](docs/screenshots/diff.png)

Press `d` on a repo with changes. Its changed files are listed on the left, grouped by folder, and the selected file's diff is on the right. Files are marked `M` modified, `A` added, `D` deleted, `R` renamed or `?` untracked. Staged and unstaged edits are shown together as one diff against the last commit, and an untracked file is shown as all added lines.

| Key | Action |
| --- | --- |
| `↑` `↓` / `j` `k` | Switch file, or scroll once you're in the diff |
| `enter` / `tab` | Move into the diff (`tab` again, or `esc`, goes back to the files) |
| `n` / `p` | Next or previous file, from either side |
| `space` / `b` | Page down or up |
| `g` / `G` | Top or bottom of the diff |
| `a` | Stage the file, or unstage it if it's all staged already |
| `c` | Commit the staged files, with a one-line message |
| `e` | Open the file at the line on screen in `$VISUAL` or `$EDITOR`, or else in Neovim, Vim or vi, whichever is installed |
| `y` | Copy the file's path |
| `<` / `>` | Make the file list narrower or wider |
| `{` / `}` | Move the line between the old and new versions left or right, side by side |
| `=` | Put the file list and that line back where they started |
| `s` | Switch between side by side (the default) and unified |
| `t` | Switch between the GitHub dark and GitHub light themes |
| `r` | Reload the files and the diff |
| `?` | Show every key |
| `esc` | Back |

In the file list, `●` marks a staged file and `◐` one that is only partly staged. Committing runs your git hooks as usual.

You can also use the mouse: click a file to open it, click the diff to scroll it with the keys, drag the edge between the two to resize them, drag the line between the old and new versions to move it, and use the wheel over either side. To select text in the diff view, hold your terminal's bypass key while dragging (usually `shift`, or `option` in iTerm2 and `fn` in Terminal).

An open diff keeps up with the working folder by itself: every 3 seconds it reads the files again, so you can watch edits land as an editor or an agent makes them, without losing your place. `r` reloads it at once. A stash doesn't change, so it isn't reread.

![Unified diff](docs/screenshots/diff-unified.png)

Diffs are coloured like on GitHub, with syntax highlighting and the changed words marked. repotui starts with the dark or light theme depending on your terminal's background.

![Diff in the GitHub light theme](docs/screenshots/diff-light.png)

### Bringing back stashes

Press `z` to list the selected repo's stashes, including ones made outside repotui.

| Key | Action |
| --- | --- |
| `enter` | Look through the stash's files in the diff view |
| `a` | Apply the whole stash and keep it |
| `p` | Pop: apply the whole stash, then remove it |
| `esc` | Back |

While looking through a stash, `a` applies just the selected file and `A` applies everything. The stash is kept either way. If a file has changed since it was stashed, git merges the two, which can leave conflicts to resolve. If it clashes with edits you haven't committed, nothing is applied.

### Searching

![Searching repos](docs/screenshots/search.png)

## How it behaves

- **Pull** only fast-forwards (`git pull --ff-only`). If your branch has diverged, nothing is merged and the error shows in the activity panel.
- **Fetch** prunes branches that were deleted on the remote.
- **Stash** includes untracked files and labels each stash `repotui <date time>`, so you can find it in `git stash list`.
- **master/main** uses the remote's default branch, falling back to a local `master` or `main`.
- Any git command that takes longer than 60 seconds is stopped and reported as timed out, or 15 seconds for one that only reads the repo.
- git never prompts for credentials, and ssh never asks for a passphrase or about an unknown host; a command that needs them fails instead of hanging.
- The background refresh takes no locks, so it never gets in the way of git commands you run yourself. At most 8 repos are read at once, and at most 6 pulls or fetches run at once.
- Your choices are saved in `repotui/state.json` in your config folder (`~/Library/Application Support` on macOS, `~/.config` on Linux).

## Development

| Package | What it does |
| --- | --- |
| `internal/git` | Reads and changes repos by running git |
| `internal/workspace` | Decides which repos to show, from the folder and `.repotui.conf` |
| `internal/diff` | Turns one file's diff into coloured lines, GitHub style |
| `internal/tui` | The screens and keys |

```bash
go test ./...
```

The tests run against throwaway git repos with a local remote, so they need no network and ignore your own git config.

The screenshots above are generated from a folder of fake repos. To regenerate them, install [freeze](https://github.com/charmbracelet/freeze) and run:

```bash
go test -tags screenshots -run TestScreenshots ./internal/tui
```
