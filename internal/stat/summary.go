package stat

import (
	"fmt"
	"io"
	"time"
)

type summary struct {
	total, activeDays            int
	currentStreak, longestStreak int
	busiestDaysAgo, busiestCount int
}

func summarize(commits map[int]int, w window) summary {
	s := summary{}
	run := 0

	offset := calcOffset(w.end)
	for day := range w.days {
		count := commits[day+offset]
		if count == 0 {
			run = 0
			continue
		}

		s.total += count
		s.activeDays++
		run++
		s.longestStreak = max(s.longestStreak, run)
		if s.busiestCount < count {
			s.busiestCount = count
			s.busiestDaysAgo = day
		}
	}

	start := 0
	if commits[offset] == 0 {
		start = 1
	}
	for day := start; day < w.days && commits[day+offset] > 0; day++ {
		s.currentStreak++
	}

	return s
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func printSummary(out io.Writer, s summary, w window) {
	fmt.Fprintln(out)
	if s.total == 0 {
		fmt.Fprintln(out, "No commits in this period")
		return
	}

	fmt.Fprintf(out, "%s on %d of %s\n", plural(s.total, "commit"), s.activeDays, plural(w.days, "day"))
	if w.current {
		fmt.Fprintf(out, "Current streak: %s | ", plural(s.currentStreak, "day"))
	}
	fmt.Fprintf(out, "Longest streak: %s\n", plural(s.longestStreak, "day"))

	busiest := w.end.AddDate(0, 0, -s.busiestDaysAgo)
	fmt.Fprintf(out, "Busiest day: %s (%s)\n", busiest.Format(time.DateOnly), plural(s.busiestCount, "commit"))
}
