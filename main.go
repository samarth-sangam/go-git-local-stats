package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"time"

	"github.com/samarth-sangam/go-git-local-stats/internal/cli"
	"github.com/samarth-sangam/go-git-local-stats/internal/color"
	"github.com/samarth-sangam/go-git-local-stats/internal/commitcache"
	"github.com/samarth-sangam/go-git-local-stats/internal/config"
	"github.com/samarth-sangam/go-git-local-stats/internal/emails"
	"github.com/samarth-sangam/go-git-local-stats/internal/gitconfig"
	"github.com/samarth-sangam/go-git-local-stats/internal/list"
	"github.com/samarth-sangam/go-git-local-stats/internal/scan"
	"github.com/samarth-sangam/go-git-local-stats/internal/stat"
	"github.com/samarth-sangam/go-git-local-stats/internal/terminal"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func authorEmails(flagEmail string, saved []string) ([]string, error) {
	if flagEmail != "" {
		return []string{flagEmail}, nil
	}

	email, err := gitconfig.GitEmail()
	if err != nil {
		if errors.Is(err, gitconfig.EmailNotConfigured) {
			if len(saved) > 0 {
				return slices.Clone(saved), nil
			}
			return nil, fmt.Errorf("%w; pass -email or save one with -add-email", err)
		}
		return nil, err
	}

	return append([]string{email}, saved...), nil
}

func commitCacheDir() string {
	dir, err := commitcache.DefaultDir()
	if err != nil {
		slog.Warn("Could not find the cache folder, continuing without a cache", "error", err)
		return ""
	}
	return dir
}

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
		if err := scan.RemoveFolder(opts.Remove, false, commitCacheDir(), out); err != nil {
			fmt.Fprintf(errOut, "go-git-local-stats: %v\n", err)
			return 1
		}
		return 0
	}

	if opts.RemoveRecursive != "" {
		if err := scan.RemoveFolder(opts.RemoveRecursive, true, commitCacheDir(), out); err != nil {
			fmt.Fprintf(errOut, "go-git-local-stats: %v\n", err)
			return 1
		}
		return 0
	}

	if opts.AddEmail != "" {
		if err := emails.AddEmail(opts.AddEmail, out); err != nil {
			fmt.Fprintf(errOut, "go-git-local-stats: %v\n", err)
			return 1
		}
		return 0
	}

	if opts.RemoveEmail != "" {
		if err := emails.RemoveEmail(opts.RemoveEmail, out); err != nil {
			fmt.Fprintf(errOut, "go-git-local-stats: %v\n", err)
			return 1
		}
		return 0
	}

	filePath, err := config.GetDefaultFile()
	if err != nil {
		fmt.Fprintf(errOut, "go-git-local-stats: %v\n", err)
		return 1
	}

	cfg, err := config.Load(filePath)
	if err != nil {
		fmt.Fprintf(errOut, "go-git-local-stats: %v\n", err)
		return 1
	}

	if opts.List {
		email, err := gitconfig.GitEmail()
		if err != nil && !errors.Is(err, gitconfig.EmailNotConfigured) {
			fmt.Fprintf(errOut, "go-git-local-stats: could not read the global Git email: %v\n", err)
		}
		list.Print(cfg, email, out)
		return 0
	}

	authors, err := authorEmails(opts.Email, cfg.Emails)
	if err != nil {
		fmt.Fprintf(errOut, "go-git-local-stats: %v\n", err)
		return 1
	}

	statOpts := stat.Options{
		Back:        opts.Back,
		Days:        opts.Days,
		AllBranches: opts.AllBranches,
		ByRepo:      opts.ByRepo,
		JSON:        opts.JSON,
		SVG:         opts.SVG,
		Width:       terminal.Width(out),
		ByWeekday:   opts.ByWeekday,
		ByHour:      opts.ByHour,
	}

	if opts.SVG || color.Enabled(opts.Color, out) {
		statOpts.Palette, err = cfg.Heatmap.Palette()
		if err != nil {
			fmt.Fprintf(errOut, "go-git-local-stats: %v\n", err)
			return 1
		}
	}

	if !opts.NoCache {
		statOpts.CacheDir = commitCacheDir()
	}

	err = stat.Stats(authors, cfg.Repositories, time.Now(), statOpts, out)
	if err != nil {
		fmt.Fprintf(errOut, "go-git-local-stats: %v\n", err)
		return 1
	}

	return 0
}

func main() {
	if code := run(os.Args[1:], os.Stdout, os.Stderr); code != 0 {
		os.Exit(code)
	}
}
