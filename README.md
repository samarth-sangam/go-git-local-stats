# go-git-local-stats

`go-git-local-stats` is a small Go command-line tool that displays a six-month
contribution heatmap from Git repositories stored on your local machine.

It scans commit author emails across each configured repository and aggregates
commits by day. Repositories are added once and stored for later use.

## Features

- Displays a GitHub-style, terminal-based contribution heatmap
- Filters commits by author email
- Aggregates commits from multiple local repositories
- Recursively discovers Git repositories
- Caches repository paths in `~/.go-git-local-stats`
- Skips `node_modules` and `vendor` directories
- Prevents duplicate repository entries

## Requirements

- Go 1.27 or later
- A terminal that supports ANSI colors

## Installation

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

The tool detects directories containing `.git` and prints each repository it
finds. Repository paths are saved in `~/.go-git-local-stats`, with one path per
line. Existing entries are retained, and duplicates are removed.

## Display commit statistics

Run the tool with the email address used by your Git commits:

```sh
go run . -email you@example.com
```

You can find the email configured for Git with:

```sh
git config user.email
```

The default email is `your@example.com`, so pass `-email` unless that is your
actual commit author email.

## Heatmap colors

Cells are colored according to the number of matching commits:

| Commits | Display | Color |
| --- | --- | --- |
| 0 | No commits | No background color |
| 1-4 | Low | Gray |
| 5-9 | Medium | Yellow |
| 10+ | High | Green |

Today is highlighted separately, and commits older than the six-month display
range are ignored.

## Configuration

Repository paths are stored in:

```text
~/.go-git-local-stats
```

You can edit this file manually if needed. Keep one absolute repository path
per line.

## Testing

Run the test suite from the repository root:

```sh
go test ./...
```
