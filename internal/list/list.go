package list

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/go-git/go-git/v6"
	"github.com/samarth-sangam/go-git-local-stats/internal/config"
	"github.com/samarth-sangam/go-git-local-stats/internal/gitrepo"
)

func repoStatus(path string) string {
	repo, err := gitrepo.Open(path)
	switch {
	case err == nil:
		_ = repo.Close()
		return ""
	case errors.Is(err, fs.ErrNotExist):
		return "missing"
	case errors.Is(err, git.ErrRepositoryNotExists):
		return "not a Git repository"
	default:
		return fmt.Sprintf("cannot be opened: %v", err)
	}
}

func printRepositories(repos []string, out io.Writer) {
	if len(repos) == 0 {
		fmt.Fprintln(out, "No saved repositories; add some with -add")
		return
	}

	fmt.Fprintf(out, "Repositories (%d):\n\n", len(repos))
	for _, repo := range repos {
		if status := repoStatus(repo); status != "" {
			fmt.Fprintf(out, "%s (%s)\n", repo, status)
			continue
		}
		fmt.Fprintln(out, repo)
	}
}

func printEmails(saved []string, globalEmail string, out io.Writer) {
	lines := make([]string, 0, len(saved)+1)
	if globalEmail != "" {
		lines = append(lines, globalEmail+" (global)")
	}
	for _, email := range saved {
		if !strings.EqualFold(email, globalEmail) {
			lines = append(lines, email)
		}
	}

	if len(lines) == 0 {
		fmt.Fprintln(out, "No emails; save one with -add-email")
		return
	}

	fmt.Fprintf(out, "Emails (%d):\n\n", len(lines))
	for _, line := range lines {
		fmt.Fprintln(out, line)
	}
}

func Print(cfg config.Config, globalEmail string, out io.Writer) {
	printRepositories(cfg.Repositories, out)
	fmt.Fprintln(out)
	printEmails(cfg.Emails, globalEmail, out)
}
