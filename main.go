package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/samarth-sangam/go-git-local-stats/internal/cli"
	"github.com/samarth-sangam/go-git-local-stats/internal/gitconfig"
	"github.com/samarth-sangam/go-git-local-stats/internal/scan"
	"github.com/samarth-sangam/go-git-local-stats/internal/stat"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func run(args []string, out, errOut io.Writer) int {
	opts, err := cli.ParseOptions(args, errOut)
	if err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 1
	}

	if opts.ShowVersion {
		fmt.Fprintf(out, "go-git-local-stats %s (%s, %s)\n", version, commit, date)
		return 0
	}

	if opts.Folder != "" {
		if err := scan.CacheFolder(opts.Folder, out); err != nil {
			fmt.Fprintf(errOut, "go-git-local-stats: %v\n", err)
			return 1
		}
		return 0
	}

	if opts.Remove != "" {
		if err := scan.RemoveFolder(opts.Remove, false, out); err != nil {
			fmt.Fprintf(errOut, "go-git-local-stats: %v\n", err)
			return 1
		}
		return 0
	}

	if opts.RemoveRecursive != "" {
		if err := scan.RemoveFolder(opts.RemoveRecursive, true, out); err != nil {
			fmt.Fprintf(errOut, "go-git-local-stats: %v\n", err)
			return 1
		}
		return 0
	}

	repos, err := scan.GetConfiguredRepos()
	if err != nil {
		fmt.Fprintf(errOut, "go-git-local-stats: %v\n", err)
		return 1
	}

	email := opts.Email
	if email == "" {
		email, err = gitconfig.GitEmail()
		if err != nil {
			fmt.Fprintf(errOut, "go-git-local-stats: %v\n", err)
			return 1
		}
	}
	stat.Stats([]string{email}, repos, time.Now(), opts.Back, out)
	return 0
}

func main() {
	if code := run(os.Args[1:], os.Stdout, os.Stderr); code != 0 {
		os.Exit(code)
	}
}
