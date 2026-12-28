package stat

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
)

func TestWeekdayBars(t *testing.T) {
	for _, daysBack := range []int{0, 1} { // the window ends on Sunday, then Saturday
		now := fixedNow.AddDate(0, 0, -daysBack)
		t.Run(now.Weekday().String(), func(t *testing.T) {
			w := newWindow(now, 0, 14)
			commits := initialCommitMap(w.oldestDay())
			want := make([]int, 7)
			for daysAgo := range w.days {
				commits[daysAgo+calcOffset(now)] = daysAgo + 1
				want[now.AddDate(0, 0, -daysAgo).Weekday()] += daysAgo + 1
			}
			commits[w.days+calcOffset(now)] = 100 // older than the window

			got := make([]int, 0, 7)
			labels := make([]string, 0, 7)
			for _, b := range weekdayBars(commits, w) {
				got = append(got, b.count)
				labels = append(labels, b.label)
			}
			assert.SliceEqual(t, got, want)
			assert.SliceEqual(t, labels, []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"})
		})
	}
}

func TestPrintBars(t *testing.T) {
	for _, c := range []struct {
		name  string
		bars  []bar
		width int
		want  string
	}{
		{"none", nil, 0, ""},
		{"all zero", []bar{{"Sun", 0}, {"Mon", 0}}, 0, ""},
		{"scaled and aligned", []bar{{"Sun", 100}, {"Mon", 50}, {"Tue", 1}, {"Wed", 0}}, 0,
			"\nCommits by weekday:\n\n" +
				"Sun  100  " + strings.Repeat("#", 40) + "\n" +
				"Mon   50  " + strings.Repeat("#", 20) + "\n" +
				"Tue    1  #\n" +
				"Wed    0\n"},
		{"wide terminal", []bar{{"Sun", 2}}, 200, "\nCommits by weekday:\n\nSun  2  " + strings.Repeat("#", 40) + "\n"},
		{"narrow terminal", []bar{{"Sun", 2}, {"Mon", 1}}, 18, "\nCommits by weekday:\n\nSun  2  ##########\nMon  1  #####\n"},
		{"tiny terminal", []bar{{"Sun", 2}}, 3, "\nCommits by weekday:\n\nSun  2  #\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := &bytes.Buffer{}
			printBars(out, "weekday", c.bars, c.width)
			assert.Equal(t, out.String(), c.want)
		})
	}
}

func TestStatsByWeekday(t *testing.T) {
	const target = "me@example.com"
	dirA, repoA := initRepo(t)
	dirB, repoB := initRepo(t)

	// The first commit is identical in both, so it is counted once.
	commitAs(t, repoA, target, fixedNow.AddDate(0, 0, -6)) // Monday
	commitAs(t, repoB, target, fixedNow.AddDate(0, 0, -6))
	commitAs(t, repoB, target, fixedNow.AddDate(0, 0, -100)) // Friday
	commitAs(t, repoB, target, fixedNow)                     // Sunday

	render := func(opts Options) string {
		out := &bytes.Buffer{}
		opts.Days = DefaultDays
		assert.NoError(t, Stats([]string{target}, []string{dirA, dirB}, fixedNow, opts, out))
		return out.String()
	}

	full := strings.Repeat("#", 40)
	weekdays := "\nCommits by weekday:\n\nSun  1  " + full + "\nMon  1  " + full +
		"\nTue  0\nWed  0\nThu  0\nFri  1  " + full + "\nSat  0\n"
	without := render(Options{})
	assert.Equal(t, render(Options{ByWeekday: true}), without+weekdays)

	repos := strings.TrimPrefix(render(Options{ByRepo: true}), without)
	assert.Equal(t, render(Options{ByWeekday: true, ByRepo: true}), without+weekdays+repos)

	// The heatmap is cut to one week, but the breakdown still covers them all.
	assert.Contains(t, render(Options{ByWeekday: true, Width: 9}), "\nFri  1  #\n")
}

func TestHourBars(t *testing.T) {
	bars := hourBars([24]int{0: 3, 9: 1, 23: 2})
	assert.RequireEqual(t, len(bars), 24)
	for hour, want := range map[int]bar{0: {"00:00", 3}, 1: {"01:00", 0}, 9: {"09:00", 1}, 23: {"23:00", 2}} {
		assert.Equal(t, bars[hour], want)
	}
}

func TestStatsByHour(t *testing.T) {
	const target = "me@example.com"
	dir, repo := initRepo(t)
	commitAs(t, repo, target, fixedNow.AddDate(0, 0, -100)) // 12:00
	commitAs(t, repo, target, fixedNow.Add(-3*time.Hour))   // 09:00
	commitAs(t, repo, target, fixedNow)                     // 12:00

	render := func(opts Options) string {
		out := &bytes.Buffer{}
		opts.Days = DefaultDays
		assert.NoError(t, Stats([]string{target}, []string{dir}, fixedNow, opts, out))
		return out.String()
	}

	var hours strings.Builder
	hours.WriteString("\nCommits by hour:\n\n")
	for hour := range 24 {
		switch hour {
		case 9:
			hours.WriteString("09:00  1  ")
			hours.WriteString(strings.Repeat("#", 20))
			hours.WriteString("\n")
		case 12:
			hours.WriteString("12:00  2  ")
			hours.WriteString(strings.Repeat("#", 40))
			hours.WriteString("\n")
		default:
			fmt.Fprintf(&hours, "%02d:00  0\n", hour)
		}
	}

	without := render(Options{})
	assert.Equal(t, render(Options{ByHour: true}), without+hours.String())

	weekdays := strings.TrimPrefix(render(Options{ByWeekday: true}), without)
	repos := strings.TrimPrefix(render(Options{ByRepo: true}), without)
	assert.Equal(t, render(Options{ByWeekday: true, ByHour: true, ByRepo: true}), without+weekdays+hours.String()+repos)
	assert.Contains(t, render(Options{ByHour: true, Width: 11}), "\n12:00  2  #\n")
}
