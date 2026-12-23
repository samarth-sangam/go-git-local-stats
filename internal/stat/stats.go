package stat

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/object"
	"golang.org/x/sync/errgroup"
)

const (
	outOfRange                     = 99999
	daysInLastSixMonths            = 183
	weeksInLastSixMonths           = 26
	numberOfDaysInAWeekZeroIndexed = 6
	daysPerPage                    = weeksInLastSixMonths * 7
	maxScanWorkers                 = 4
)

var errEmptyRepo = errors.New("repo is empty")

type column [7]int

type window struct {
	end     time.Time
	current bool
}

type repoResult struct {
	commits map[int]int
	err     error
}

func newWindow(now time.Time, back int) window {
	return window{end: now.AddDate(0, 0, -back*daysPerPage), current: back == 0}
}

func calcOffset(now time.Time) int {
	return numberOfDaysInAWeekZeroIndexed - int(now.Weekday())
}

func getBeginningOfDay(t time.Time) time.Time {
	year, month, day := t.Date()
	startOfDay := time.Date(year, month, day, 0, 0, 0, 0, t.Location())
	return startOfDay
}

func countDaysSinceDate(date, now time.Time) int {
	days := 0
	now = getBeginningOfDay(now)
	date = getBeginningOfDay(date.In(now.Location()))
	for date.Before(now) {
		date = date.AddDate(0, 0, 1)
		days++
		if days > daysInLastSixMonths {
			return outOfRange
		}
	}

	return days
}

func populateCommits(lowercaseEmailsSet map[string]struct{}, repoPath string, w window) (map[int]int, error) {
	commits := make(map[int]int)
	repo, err := git.PlainOpen(repoPath)
	if err != nil {
		return nil, err
	}

	ref, err := repo.Head()
	if err != nil {
		if errors.Is(err, plumbing.ErrReferenceNotFound) {
			return commits, errEmptyRepo
		}
		return nil, err
	}

	since := getBeginningOfDay(w.end).AddDate(0, 0, -(daysInLastSixMonths + 7))
	iterator, err := repo.Log(&git.LogOptions{From: ref.Hash(),
		Since: &since})
	if err != nil {
		return nil, err
	}
	defer iterator.Close()

	offset := calcOffset(w.end)
	endDay := getBeginningOfDay(w.end)
	err = iterator.ForEach(func(c *object.Commit) error {
		if _, ok := lowercaseEmailsSet[strings.ToLower(c.Author.Email)]; !ok {
			return nil
		}

		if !w.current && getBeginningOfDay(c.Author.When.In(w.end.Location())).After(endDay) {
			return nil
		}

		daysAgo := countDaysSinceDate(c.Author.When, w.end)
		if daysAgo == outOfRange {
			return nil
		}

		commits[daysAgo+offset]++
		return nil
	})

	return commits, err
}

func initialCommitMap(daysInMap int) map[int]int {
	commits := make(map[int]int, daysInMap+1)
	for i := daysInMap; i >= 0; i-- {
		commits[i] = 0
	}
	return commits
}

func mergeCommits(total, repo map[int]int) {
	for day, count := range repo {
		total[day] += count
	}
}

func getCommitsFromRepositoriesBy(emails []string, repos []string, w window) map[int]int {
	lowercaseEmailsSet := make(map[string]struct{}, len(emails))
	for _, email := range emails {
		lowercaseEmailsSet[strings.ToLower(email)] = struct{}{}
	}

	results := make([]repoResult, len(repos))

	var group errgroup.Group
	group.SetLimit(maxScanWorkers)
	for i, path := range repos {
		group.Go(func() error {
			commits, err := populateCommits(lowercaseEmailsSet, path, w)
			results[i] = repoResult{commits: commits, err: err}
			return nil
		})
	}
	_ = group.Wait()

	daysInMap := daysInLastSixMonths
	commits := initialCommitMap(daysInMap)

	for i, result := range results {
		switch {
		case errors.Is(result.err, errEmptyRepo):
			slog.Warn("Repo is empty " + repos[i])
		case result.err != nil:
			slog.Warn("Could not access repo "+repos[i], "error", result.err)
		}
		mergeCommits(commits, result.commits)
	}

	return commits
}

func buildCols(commits map[int]int) map[int]column {
	cols := make(map[int]column)

	for k, count := range commits {
		week := int(k / 7)
		day := k % 7
		col := cols[week]
		col[day] = count
		cols[week] = col
	}

	return cols
}

func printMonths(out io.Writer, now time.Time) {
	week := getBeginningOfDay(now).AddDate(0, 0, -daysInLastSixMonths)
	month := week.Month()
	fmt.Fprint(out, "     ")
	for {
		if week.Month() != month {
			fmt.Fprintf(out, "%-4s", week.Month().String()[:3])
			month = week.Month()
		} else {
			fmt.Fprint(out, "    ")
		}

		week = week.AddDate(0, 0, 7)
		if week.After(now) {
			break
		}
	}

	fmt.Fprintln(out, "")
}

func printDayCol(writer io.Writer, day int) {
	out := "     "
	switch day {
	case 5:
		out = " Mon "
	case 3:
		out = " Wed "
	case 1:
		out = " Fri "
	}

	fmt.Fprint(writer, out)
}

func printCell(out io.Writer, val int, today bool) {
	escape := "\033[0;37;30m"
	switch {
	case val > 0 && val < 5:
		escape = "\033[1;30;47m"
	case val >= 5 && val < 10:
		escape = "\033[1;30;43m"
	case val >= 10:
		escape = "\033[1;30;42m"
	}

	if today {
		escape = "\033[1;37;45m"
	}

	if val == 0 {
		fmt.Fprint(out, escape+"  - "+"\033[0m")
		return
	}

	str := "  %d "
	switch {
	case val >= 100:
		str = "%d "
	case val >= 10:
		str = " %d "
	}

	fmt.Fprintf(out, escape+str+"\033[0m", val)
}

func printCells(out io.Writer, columns map[int]column, w window) {
	printMonths(out, w.end)
	offset := calcOffset(w.end)
	for j := 6; j >= 0; j-- {
		for i := weeksInLastSixMonths + 1; i >= 0; i-- {
			if i == weeksInLastSixMonths+1 {
				printDayCol(out, j)
			}

			if col, ok := columns[i]; ok {
				if i == 0 && j == offset {
					printCell(out, col[j], w.current)
					continue
				}

				printCell(out, col[j], false)
				continue
			}
			printCell(out, 0, false)
		}
		fmt.Fprintln(out, "")
	}
}

func printCommitStats(out io.Writer, commits map[int]int, w window) {
	cols := buildCols(commits)
	if !w.current {
		start := w.end.AddDate(0, 0, -daysInLastSixMonths)
		fmt.Fprintf(out, "%s to %s\n", start.Format(time.DateOnly), w.end.Format(time.DateOnly))
	}
	printCells(out, cols, w)
}

func Stats(emails []string, repos []string, now time.Time, back int, out io.Writer) {
	w := newWindow(now, back)
	commits := getCommitsFromRepositoriesBy(emails, repos, w)
	printCommitStats(out, commits, w)
}
