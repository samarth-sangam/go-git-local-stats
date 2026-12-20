package stat

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/samarth-sangam/go-git-local-stats/scan"
)

const (
	outOfRange                     = 99999
	daysInLastSixMonths            = 183
	weeksInLastSixMonths           = 26
	numberOfDaysInAWeekZeroIndexed = 6
)

type column [7]int

func calcOffset() int {
	return numberOfDaysInAWeekZeroIndexed - int(time.Now().Weekday())
}

func getBeginningOfDay(t time.Time) time.Time {
	year, month, day := t.Date()
	startOfDay := time.Date(year, month, day, 0, 0, 0, 0, t.Location())
	return startOfDay
}

func countDaysSinceDate(date time.Time) int {
	days := 0
	now := getBeginningOfDay(time.Now())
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

func PopulateAndGetCommit(email string, file string, commits map[int]int) error {
	repo, err := git.PlainOpen(file)
	if err != nil {
		return err
	}

	ref, err := repo.Head()
	if err != nil {
		if errors.Is(err, plumbing.ErrReferenceNotFound) {
			slog.Warn("Repo is empty " + file)
			return nil
		}
		return err
	}

	since := getBeginningOfDay(time.Now()).AddDate(0, 0, -(daysInLastSixMonths + 7))
	iterator, err := repo.Log(&git.LogOptions{From: ref.Hash(),
		Since: &since})
	if err != nil {
		return err
	}
	defer iterator.Close()

	offset := calcOffset()
	err = iterator.ForEach(func(c *object.Commit) error {
		if c.Author.Email != email {
			return nil
		}

		daysAgo := countDaysSinceDate(c.Author.When)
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

func getCommitsFromRepositoriesBy(email string) (map[int]int, error) {
	repos, err := scan.GetConfiguredRepos()
	if err != nil {
		return nil, err
	}
	daysInMap := daysInLastSixMonths

	commits := make(map[int]int, daysInMap+1)
	for i := daysInMap; i >= 0; i-- {
		commits[i] = 0
	}

	for _, path := range repos {
		err = PopulateAndGetCommit(email, path, commits)
		if err != nil {
			slog.Warn("Could not access repo " + path)
		}
	}

	return commits, nil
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

func printMonths() {
	week := getBeginningOfDay(time.Now()).Add(-(daysInLastSixMonths * time.Hour * 24))
	month := week.Month()
	fmt.Print("     ")
	for {
		if week.Month() != month {
			fmt.Printf("%-4s", week.Month().String()[:3])
			month = week.Month()
		} else {
			fmt.Printf("    ")
		}

		week = week.Add(7 * time.Hour * 24)
		if week.After(time.Now()) {
			break
		}
	}

	fmt.Println("")
}

func printDayCol(day int) {
	out := "     "
	switch day {
	case 5:
		out = " Mon "
	case 3:
		out = " Wed "
	case 1:
		out = " Fri "
	}

	fmt.Print(out)
}

func printCell(val int, today bool) {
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
		fmt.Print(escape + "  - " + "\033[0m")
		return
	}

	str := "  %d "
	switch {
	case val >= 100:
		str = "%d "
	case val >= 10:
		str = " %d "
	}

	fmt.Printf(escape+str+"\033[0m", val)
}

func printCells(columns map[int]column) {
	printMonths()
	offset := calcOffset()
	for j := 6; j >= 0; j-- {
		for i := weeksInLastSixMonths + 1; i >= 0; i-- {
			if i == weeksInLastSixMonths+1 {
				printDayCol(j)
			}

			if col, ok := columns[i]; ok {
				if i == 0 && j == offset {
					printCell(col[j], true)
					continue
				}

				printCell(col[j], false)
				continue
			}
			printCell(0, false)
		}
		fmt.Println("")
	}
}

func printCommitStats(commits map[int]int) {
	cols := buildCols(commits)
	printCells(cols)
}

func Stats(email string) error {
	commits, err := getCommitsFromRepositoriesBy(email)
	if err != nil {
		return err
	}

	printCommitStats(commits)
	return nil
}
