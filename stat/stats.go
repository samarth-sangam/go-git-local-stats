package stat

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/object"
)

const (
	outOfRange                     = 99999
	daysInLastSixMonths            = 183
	weeksInLastSixMonths           = 26
	numberOfDaysInAWeekZeroIndexed = 6
)

type column [7]int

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

func PopulateAndGetCommit(email string, repoPath string, commits map[int]int, now time.Time) error {
	repo, err := git.PlainOpen(repoPath)
	if err != nil {
		return err
	}

	ref, err := repo.Head()
	if err != nil {
		if errors.Is(err, plumbing.ErrReferenceNotFound) {
			slog.Warn("Repo is empty " + repoPath)
			return nil
		}
		return err
	}

	since := getBeginningOfDay(now).AddDate(0, 0, -(daysInLastSixMonths + 7))
	iterator, err := repo.Log(&git.LogOptions{From: ref.Hash(),
		Since: &since})
	if err != nil {
		return err
	}
	defer iterator.Close()

	offset := calcOffset(now)
	err = iterator.ForEach(func(c *object.Commit) error {
		if c.Author.Email != email {
			return nil
		}

		daysAgo := countDaysSinceDate(c.Author.When, now)
		if daysAgo == outOfRange {
			return nil
		}

		commits[daysAgo+offset]++
		return nil
	})

	if err != nil {
		return err
	}

	return nil
}

func getCommitsFromRepositoriesBy(email string, repos []string, now time.Time) map[int]int {
	daysInMap := daysInLastSixMonths

	commits := make(map[int]int, daysInMap+1)
	for i := daysInMap; i >= 0; i-- {
		commits[i] = 0
	}

	for _, path := range repos {
		err := PopulateAndGetCommit(email, path, commits, now)
		if err != nil {
			slog.Warn("Could not access repo " + path)
		}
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

func printCells(out io.Writer, columns map[int]column, now time.Time) {
	printMonths(out, now)
	offset := calcOffset(now)
	for j := 6; j >= 0; j-- {
		for i := weeksInLastSixMonths + 1; i >= 0; i-- {
			if i == weeksInLastSixMonths+1 {
				printDayCol(out, j)
			}

			if col, ok := columns[i]; ok {
				if i == 0 && j == offset {
					printCell(out, col[j], true)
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

func printCommitStats(out io.Writer, commits map[int]int, now time.Time) {
	cols := buildCols(commits)
	printCells(out, cols, now)
}

func Stats(email string, repos []string, now time.Time, out io.Writer) {
	commits := getCommitsFromRepositoriesBy(email, repos, now)
	printCommitStats(out, commits, now)
}
