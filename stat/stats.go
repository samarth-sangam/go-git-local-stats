package stat

import (
	"fmt"
	"sort"
	"time"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/samarth-sangam/go-git-local-stats/scan"
)

const (
	outOfRange           = 99999
	daysInLastSixMonths  = 183
	weeksInLastSixMonths = 26
)

type column []int

func calcOffset() int {
	var offset int
	weekday := time.Now().Weekday()

	switch weekday {
	case time.Sunday:
		offset = 7
	case time.Monday:
		offset = 6
	case time.Tuesday:
		offset = 5
	case time.Wednesday:
		offset = 4
	case time.Thursday:
		offset = 3
	case time.Friday:
		offset = 2
	case time.Saturday:
		offset = 1
	}

	return offset
}

func getBeginningOfDay(t time.Time) time.Time {
	year, month, day := t.Date()
	startOfDay := time.Date(year, month, day, 0, 0, 0, 0, t.Location())
	return startOfDay
}

func countDaysSinceDate(date time.Time) int {
	days := 0
	now := getBeginningOfDay(time.Now())
	for date.Before(now) {
		date = date.Add(time.Hour * 24)
		days++
		if days > daysInLastSixMonths {
			return outOfRange
		}
	}

	return days
}

func PopulateAndGetCommit(email string, file scan.File, commits map[int]int) map[int]int {
	repo, err := git.PlainOpen(file.Name)
	if err != nil {
		panic(err)
	}

	ref, err := repo.Head()
	if err != nil {
		return commits
	}

	iterator, err := repo.Log(&git.LogOptions{From: ref.Hash()})
	if err != nil {
		panic(err)
	}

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
		panic(err)
	}

	return commits
}

func getCommitsFromRepositoriesBy(email string) map[int]int {
	file := scan.GetDefaultFile()
	repos := file.ParseFile()
	daysInMap := daysInLastSixMonths

	commits := make(map[int]int, daysInMap+1)
	for i := daysInMap; i >= 0; i-- {
		commits[i] = 0
	}

	for _, path := range repos {
		commits = PopulateAndGetCommit(email, path, commits)
	}

	return commits
}

func sortMapsIntoSlice(m map[int]int) []int {
	keys := []int{}
	for k := range m {
		keys = append(keys, k)
	}

	sort.Ints(keys)
	return keys
}

func buildCols(keys []int, commits map[int]int) map[int]column {
	cols := make(map[int]column)
	col := column{}

	for _, k := range keys {
		week := int(k / 7)
		daysInWeek := k % 7

		if daysInWeek == 0 {
			col = column{}
		}

		col = append(col, commits[k])

		if daysInWeek == 6 {
			cols[week] = col
		}
	}

	return cols
}

func printMonths() {
	week := getBeginningOfDay(time.Now()).Add(-(daysInLastSixMonths * time.Hour * 24))
	month := week.Month()
	fmt.Printf("        ")
	for {
		if week.Month() != month {
			fmt.Printf("%s ", week.Month().String()[:3])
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
	case 1:
		out = " Mon "
	case 3:
		out = " Wed "
	case 5:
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
	for j := 6; j >= 0; j-- {
		for i := weeksInLastSixMonths + 1; i >= 0; i-- {
			if i == weeksInLastSixMonths+1 {
				printDayCol(j)
			}

			if col, ok := columns[i]; ok && len(col) > j {
				if i == 0 && j == calcOffset()-i {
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
	keys := sortMapsIntoSlice(commits)
	cols := buildCols(keys, commits)
	printCells(cols)
}

func Stats(email string) {
	commits := getCommitsFromRepositoriesBy(email)
	printCommitStats(commits)
}
