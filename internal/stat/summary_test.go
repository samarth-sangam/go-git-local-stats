package stat

import (
	"bytes"
	"fmt"
	"testing"
	"time"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
)

func TestSummarize(t *testing.T) {
	cases := []struct {
		name    string
		days    int
		commits map[int]int // days ago: count
		want    summary
	}{
		{"none", DefaultDays, nil, summary{}},
		{"today only", DefaultDays, map[int]int{0: 1},
			summary{total: 1, activeDays: 1, currentStreak: 1, longestStreak: 1, busiestCount: 1}},
		{"today still empty", DefaultDays, map[int]int{1: 1, 2: 1},
			summary{total: 2, activeDays: 2, currentStreak: 2, longestStreak: 2, busiestDaysAgo: 1, busiestCount: 1}},
		{"streak ended", DefaultDays, map[int]int{2: 1, 3: 1},
			summary{total: 2, activeDays: 2, longestStreak: 2, busiestDaysAgo: 2, busiestCount: 1}},
		{"longest is older", DefaultDays, map[int]int{0: 1, 5: 1, 6: 1, 7: 1},
			summary{total: 4, activeDays: 4, currentStreak: 1, longestStreak: 3, busiestCount: 1}},
		{"busiest tie", DefaultDays, map[int]int{3: 4, 9: 4},
			summary{total: 8, activeDays: 2, longestStreak: 1, busiestDaysAgo: 3, busiestCount: 4}},
		{"oldest day", DefaultDays, map[int]int{DefaultDays - 1: 1},
			summary{total: 1, activeDays: 1, longestStreak: 1, busiestDaysAgo: DefaultDays - 1, busiestCount: 1}},
		{"one day window", 1, map[int]int{0: 1},
			summary{total: 1, activeDays: 1, currentStreak: 1, longestStreak: 1, busiestCount: 1}},
		{"one empty day window", 1, nil, summary{}},
		{"streak fills the window", 3, map[int]int{0: 1, 1: 1, 2: 1, 3: 1},
			summary{total: 3, activeDays: 3, currentStreak: 3, longestStreak: 3, busiestCount: 1}},
	}

	for _, now := range []time.Time{fixedNow, fixedNow.AddDate(0, 0, -1)} {
		for _, c := range cases {
			t.Run(fmt.Sprintf("%s %s", now.Weekday(), c.name), func(t *testing.T) {
				w := newWindow(now, 0, c.days)
				commits := initialCommitMap(w.oldestDay())
				for daysAgo, count := range c.commits {
					commits[daysAgo+calcOffset(now)] = count
				}

				assert.Equal(t, summarize(commits, w), c.want)
			})
		}
	}
}

func TestPrintSummary(t *testing.T) {
	one := summary{total: 1, activeDays: 1, currentStreak: 1, longestStreak: 1, busiestCount: 1}
	many := summary{total: 24, activeDays: 5, currentStreak: 2, longestStreak: 3, busiestDaysAgo: 100, busiestCount: 12}

	for _, c := range []struct {
		name string
		s    summary
		back int
		want string
	}{
		{"no commits", summary{}, 0, "\nNo commits in this period\n"},
		{"singular", one, 0, "\n1 commit on 1 of 184 days\n" +
			"Current streak: 1 day | Longest streak: 1 day\n" +
			"Busiest day: 2026-12-20 (1 commit)\n"},
		{"plural", many, 0, "\n24 commits on 5 of 184 days\n" +
			"Current streak: 2 days | Longest streak: 3 days\n" +
			"Busiest day: 2026-09-11 (12 commits)\n"},
		{"older page", many, 1, "\n24 commits on 5 of 184 days\n" +
			"Longest streak: 3 days\n" +
			"Busiest day: 2026-03-13 (12 commits)\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := &bytes.Buffer{}
			printSummary(out, c.s, newWindow(fixedNow, c.back, DefaultDays))
			assert.Equal(t, out.String(), c.want)
		})
	}
}
