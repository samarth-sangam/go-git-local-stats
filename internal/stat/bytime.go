package stat

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

const maxBarWidth = 40

type bar struct {
	label string
	count int
}

func weekdayBars(commits map[int]int, w window) []bar {
	bars := make([]bar, 7)
	for i := range bars {
		bars[i].label = time.Weekday(i).String()[:3]
	}

	offset := calcOffset(w.end)
	for day := range w.days {
		index := day + offset
		bars[numberOfDaysInAWeekZeroIndexed-index%7].count += commits[index]
	}

	return bars
}

func hourBars(hourly [24]int) []bar {
	bars := make([]bar, len(hourly))
	for hour, count := range hourly {
		bars[hour] = bar{label: fmt.Sprintf("%02d:00", hour), count: count}
	}

	return bars
}

func barLength(count, most, barWidth int) int {
	if count == 0 {
		return 0
	}
	return max(1, count*barWidth/most)
}

func printBars(out io.Writer, unit string, bars []bar, width int) {
	most := 0
	for _, b := range bars {
		most = max(most, b.count)
	}
	if most == 0 {
		return
	}

	digits := len(strconv.Itoa(most))
	barWidth := maxBarWidth
	if width > 0 {
		used := len(bars[0].label) + digits + 4 // two gaps of two spaces
		barWidth = max(1, min(maxBarWidth, width-used))
	}

	fmt.Fprintf(out, "\nCommits by %s:\n\n", unit)
	for _, b := range bars {
		line := fmt.Sprintf("%s  %*d  %s", b.label, digits, b.count, strings.Repeat("#", barLength(b.count, most, barWidth)))
		fmt.Fprintln(out, strings.TrimRight(line, " "))
	}
}
