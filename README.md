# go-git-local-stats

`go-git-local-stats` is a small Go command-line tool that displays a
contribution heatmap from Git repositories stored on your local machine. It
shows the last six months by default.

It scans commit author emails across each configured repository and aggregates
commits by day. Repositories are added once and stored for later use.

## Features

- Displays a GitHub-style, terminal-based contribution heatmap
- Aggregates commits from multiple local repositories
- Counts a commit once, even if it is in several saved repositories
- Recursively discovers Git repositories
- Prevents duplicate repository entries
- Pages back through older history in six-month steps
- Shows any length from 1 to 366 days
- Removes saved repositories individually or by folder
- Stores repositories and settings in `~/.go-git-local-stats` as JSON
- Skips configurable folder names, `node_modules` and `vendor` by default
- Filters commits by author email, ignoring case, defaulting to your global Git email
- Combines commits from several author emails you save
- Optionally counts commits on every local and remote-tracking branch
- Summarizes total commits, active days, streaks and your busiest day
- Lists saved repositories and emails, marking repositories that cannot be read
- Optionally breaks the total down by day of the week
- Optionally breaks the total down by hour of the day
- Optionally breaks the total down by repository
- Optionally prints the stats as JSON for scripts
- Optionally prints the heatmap as an SVG image, for example for a README
- Prints plain text when piped or redirected, and respects `NO_COLOR`
- Fits the heatmap to the width of your terminal
- Caches commits so large repositories load quickly after the first run
- Lets you choose the heatmap colors and commit levels

## Requirements

- A terminal that supports ANSI colors, for the colored heatmap
- Go 1.27 or later, only if you install with `go install` or build from source

## Installation

### Homebrew (macOS and Linux)

```sh
brew install samarth-sangam/tap/go-git-local-stats
```

### Download a binary

Download the archive for your platform from the
[Releases page](https://github.com/samarth-sangam/go-git-local-stats/releases),
extract it, and move `go-git-local-stats` (`go-git-local-stats.exe` on Windows)
to a directory on your `PATH`. Each release includes a `checksums.txt` file for
verifying the download.

### go install

```sh
go install github.com/samarth-sangam/go-git-local-stats@latest
```

### Build from source

Clone the repository and build the executable:

```sh
git clone https://github.com/samarth-sangam/go-git-local-stats.git
cd go-git-local-stats
go build
```

You can also run the program without building it:

```sh
go run .
```

## Add repositories

Scan a folder recursively for Git repositories:

```sh
go run . -add /path/to/projects
```

For a built executable:

```sh
./go-git-local-stats -add /path/to/projects
```

The tool detects Git repositories, including linked worktrees, submodules and
bare repositories, and prints each one it finds. Repository paths are added to
`~/.go-git-local-stats`. Existing entries are retained, and duplicates are
removed.

A worktree or submodule whose Git data is missing is skipped with a warning.
Commits on a worktree's checked-out branch are counted without `-all-branches`.
If you delete a worktree, use `-remove` to take it off the saved list.

Folders that cannot be read are skipped with a warning, and the rest are still
added. If the folder you pass to `-add` cannot be read, nothing is added. That
folder can be a symbolic link, but links found inside it are not followed.

## Remove repositories

Remove one saved repository:

```sh
go run . -remove /path/to/project
```

Remove a folder and every saved repository beneath it:

```sh
go run . -remove-recursive /path/to/projects
```

This removes the repository from the saved list and deletes its
[cache](#cache) file. Your repository files are not touched. It also works for
repositories you have already moved or deleted.

## List repositories and emails

Show the saved repositories and the author emails counted by default:

```sh
go run . -list
```

A repository that cannot be read is marked with the reason, for example
`(missing)` if its folder was moved or deleted. Nothing is removed
automatically; use `-remove` to drop an entry you no longer need. Your global
Git email is marked `(global)`.

## Display commit statistics

Run the tool with no options to see your own commits:

```sh
go run .
```

This uses the email in your global Git configuration, plus any emails saved with -add-email. An email configured for a single repository is ignored. To check or set the global email:

```sh
git config --global user.email
git config --global user.email you@example.com
```

The options in this section, along with `-json`, `-svg`, `-color` and
`-no-cache`, only affect the report. They can be combined with each other, except
`-days` with `-back` and [some options with `-svg`](#svg-image), but passing one
with `-add`, `-remove`, `-remove-recursive`, `-add-email`, `-remove-email` or
`-list` is an error:

```text
$ go-git-local-stats -list -by-repo -days 5
-by-repo and -days cannot be used with -list
```

To report on a different author, pass `-email`:

```sh
go run . -email someone@example.com
```

Emails are matched ignoring case, so `John.Doe@example.com` and
`john.doe@example.com` count as the same author. This matters when tools record
your address differently, for example the GitHub CLI or web UI and your local
`git` configuration.

If `-email` is not given, the tool counts your global email together with any
emails saved with `-add-email` (see [Author emails](#author-emails)). If no
global email is configured, the saved emails are used on their own; if there are
none, pass `-email`. Emails set through `[include]` or `[includeIf]` in your Git
configuration are not read.

A commit found in more than one saved repository, such as two clones of the same
project, is counted once. Commits are matched by hash, so rebased or
cherry-picked copies are counted separately.

By default, only the history of the checked-out branch is counted. To include
every local and remote-tracking branch, pass `-all-branches`:

```sh
go run . -all-branches
```

Remote branches are read as of your last `git fetch`. Stashes and tags are not
included. Squashed or rebased work can be counted twice while the original
branch still exists, because the new commits have different hashes.

To see older commits, pass `-back` with the number of six-month periods to go
back, from 0 (the default) to 20:

```sh
go run . -back 1   # 12 to 6 months ago
go run . -back 2   # 18 to 12 months ago
```

Each period is 26 weeks, and neighbouring periods overlap by two days. Older
periods print their date range above the heatmap.

To change how many days are shown, pass `-days` with a number from 1 to 366:

```sh
go run . -days 30    # today and the 29 days before it
go run . -days 366   # about a year
```

The count includes today, and the default is 184. Any other length prints its
date range above the heatmap, since short ranges may not show a month name.

`-days` cannot be combined with `-back`, which always moves in 26-week steps.

Each week is four characters wide, so 366 days needs a terminal up to 221
columns wide, compared with up to 117 for the default. In a narrower terminal,
only the latest weeks that fit are drawn, and a line above the heatmap says how
many. The summary, `-by-weekday`, `-by-hour`, `-by-repo` and `-json` still cover
the whole period.

To see every week, scroll sideways: keep the colors and pipe to `less`:

```sh
go run . -days 366 -color always | less -RS
```

A summary is printed below the heatmap:

```text
24 commits on 5 of 184 days
Current streak: 2 days | Longest streak: 2 days
Busiest day: 2026-09-11 (12 commits)
```

A streak is a run of days with at least one commit. If you have not committed
yet today, the current streak counts up to yesterday. Streaks only cover the
displayed period, so `-days 7` never shows more than 7. The current streak is
not shown with `-back`. If two days tie for busiest, the most recent is shown.

To also see how many commits you made on each day of the week, pass
`-by-weekday`:

```sh
go run . -by-weekday
```

```text
Commits by weekday:

Sun   1  ###
Mon   0
Tue   5  ################
Wed   0
Thu   0
Fri  12  ########################################
Sat   6  ####################
```

These are totals for the displayed period, not averages. Unless the period is a
whole number of weeks, some weekdays occur once more than others, which matters
most for short periods such as `-days 10`.

To also see what time of day you commit, pass `-by-hour`:

```sh
go run . -by-hour
```

It prints one row for each hour, from `00:00` to `23:00`. These three are from
the middle of the list:

```text
11:00  4  ################################
12:00  5  ########################################
13:00  2  ################
```

`09:00` covers 09:00 to 09:59. Hours are in your computer's time zone, even for
commits made in another one, and use the time each commit was first written, so
rebasing does not change them.

To also see how many commits came from each repository, pass `-by-repo`:

```sh
go run . -by-repo
```

```text
Commits by repository:

17  /Users/you/git/project-a
 7  /Users/you/git/project-b
```

The counts add up to the total in the summary. A commit found in several saved
repositories is credited to the one saved first, so a second clone or a worktree
can show fewer commits than it contains. Repositories with no commits to show
are left out.

## JSON output

To use the stats in a script, pass `-json`. It prints JSON instead of the
heatmap:

```sh
go run . -json | jq '.summary.commits'
go run . -json | jq -r '.daily[] | [.date, .commits] | @csv'
```

- `start` and `end` are the first and last days shown.
- `summary` has `commits`, `active_days`, `current_streak`, `longest_streak`
  and `busiest_day`. `current_streak` is `null` with `-back`, and `busiest_day`
  is `null` if there are no commits.
- `daily` has one entry per day, oldest first, including days with no commits.
- `repositories` is only present with `-by-repo`, most commits first.
- `weekdays` is only present with `-by-weekday`. It always has seven entries,
  Sunday first.
- `hours` is only present with `-by-hour`. It always has 24 entries, from hour 0
  to hour 23.

`-json` works with `-days`, `-back`, `-email`, `-all-branches`, `-by-repo`,
`-by-weekday` and `-by-hour`.
Repositories that cannot be read are reported on stderr and left out of the
counts, and the exit code is still 0.

## SVG image

To save the heatmap as an image, for example for a README, pass `-svg`:

```sh
go run . -svg > heatmap.svg
```

Then show it in Markdown:

```md
![Commit heatmap](heatmap.svg)
```

This example uses made-up commits and the default colors:

![Example commit heatmap covering six months](docs/heatmap.svg)

The image has a cell for each day, month and weekday labels, and a line with the
total and the dates covered. It is readable on light and dark pages, and uses
your [heatmap colors](#heatmap-settings) even though the output is redirected.
Colors 0 to 15, including the named ones, depend on the theme in a terminal, so
the image uses fixed versions of them. Today is not highlighted, because a saved
image does not change; run the command again to update it.

Pointing at a day shows its date and number of commits, but only if the image is
opened on its own. Browsers do not show this for an image inside a page, such as
a README on GitHub.

The image contains no emails, repository names or paths. It does contain the
number of commits on each day, so check that you are happy to share that.

`-svg` works with `-days`, `-back`, `-email`, `-all-branches` and `-no-cache`.
Every week is drawn, whatever the width of your terminal. Passing `-json`,
`-by-repo`, `-by-weekday`, `-by-hour` or `-color` with it is an error.

## Author emails

If you commit under more than one address, such as work and personal, save
the extras so they are counted together with your global email:

```sh
go run . -add-email you@work.example.com
go run . -remove-email you@work.example.com
```

Saved emails are stored in lowercase, and adding one that is already saved in
any case does nothing. Removing one ignores case too. Passing `-email` reports
on that address only and ignores saved emails, so you can still look at someone
else's commits.

## Heatmap colors

Cells are colored according to the number of matching commits. These are the
defaults; to change them, see [Heatmap settings](#heatmap-settings):

| Commits | Display | Color |
| --- | --- | --- |
| 0 | No commits | No background color |
| 1-4 | Low | Gray |
| 5-9 | Medium | Yellow |
| 10+ | High | Green |

Today is highlighted separately on the current heatmap. Commits outside the
displayed period are ignored; use `-days` to show a longer period or `-back` to
see older ones.

Colors are only used when the output is a terminal, so piped or redirected
output is plain text. To choose yourself, pass `-color`:

```sh
go run . -color always   # keep colors when piping
go run . -color never    # no colors
```

The default, `auto`, also turns colors off if the `NO_COLOR` environment
variable is set to any non-empty value, or if `TERM` is `dumb`. `-color always`
overrides both. Plain output does not mark today, which is always in the last
column. `-json` output is never colored.

## Configuration

Settings are stored as JSON in:

```text
~/.go-git-local-stats
```

The file is created on first run and looks like this:

```json
{
  "repositories": [
    "/Users/you/git/project-a",
    "/Users/you/git/project-b"
  ],
  "exclude": [
    "node_modules",
    "vendor"
  ],
  "emails": [
    "you@work.example.com"
  ]
}
```

You can edit it by hand. Comments and unknown keys are not allowed, and the
tool reports an error, without changing the file, if it is not valid JSON.

A file from an earlier version, with one path per line, is converted to this
format the first time the tool runs.

`exclude` lists folder names that `-add` skips at any depth. Names must match
exactly, including case, and cannot contain `/` or `\`. If the key is missing,
`node_modules` and `vendor` are used; set it to `[]` to skip nothing. The folder
you pass to `-add` is always scanned, even if its name is in the list.
Repositories that are already saved are not removed when you add a name here.

`emails` lists extra author emails to count alongside your global email. It is
optional; files without it work as before. Entries are stored in lowercase,
duplicates are removed, and each must be one address with no spaces, for
example `name@example.com`.

### Heatmap settings

To change the heatmap colors or the commit counts they start at, add a
`heatmap` key:

```json
{
  "repositories": [
    "/Users/you/git/project-a"
  ],
  "heatmap": {
    "levels": [
      { "from": 1, "color": "22" },
      { "from": 5, "color": "28" },
      { "from": 10, "color": "34" }
    ],
    "today": "magenta"
  }
}
```

`levels` replaces all the default levels. Each level applies from its `from`
count up to the next level, and the last one has no upper limit. You can have
any number of levels, but the first must be from 1 and each `from` must be
higher than the one before. `today` is the color of today's cell. Both keys are
optional, and the defaults are used for any you leave out.

A color is one of `black`, `red`, `green`, `yellow`, `blue`, `magenta`, `cyan`
or `white`, or a number from `"0"` to `"255"` in the 256-color terminal palette.
Numbers need quotes, and those above 15 need a terminal with 256 colors. The
names follow your terminal theme, so `white` often looks light gray. The text
color is chosen to stay readable.

Versions without this setting report `heatmap` as an unknown key, so remove it
before going back to an older version.

## Cache

Commits are cached after the first run, so later runs only read new ones. There
is one file per repository in your user cache folder:

- macOS: `~/Library/Caches/go-git-local-stats`
- Linux: `$XDG_CACHE_HOME/go-git-local-stats`, or `~/.cache/go-git-local-stats`
- Windows: `%LocalAppData%\go-git-local-stats`

The files hold commit hashes, dates and author emails, and are readable only by
you on macOS and Linux. The folder is safe to delete at any time.

To read everything from Git without using the cache, pass `-no-cache`.

## Testing

Run the test suite from the repository root:

```sh
go test ./...
```

## Releasing

Releases are cut from `main` by pushing a semantic version tag:

```sh
git switch main && git pull
git tag -a v0.1.0 -m "v0.1.0"
git push origin v0.1.0
```

The `Release` workflow then builds binaries for macOS, Linux and Windows with
GoReleaser, publishes a GitHub Release, and updates the Homebrew tap. Tags with
a pre-release suffix such as `v0.2.0-rc.1` are published as pre-releases and do
not update Homebrew.

Check the installed version with:

```sh
go-git-local-stats -version
```

## License

MIT. See [LICENSE](LICENSE).
