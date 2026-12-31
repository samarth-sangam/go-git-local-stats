package stat

import (
	"bytes"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // embed the tz database so location-based cases never depend on the host

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/object"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
	"github.com/samarth-sangam/go-git-local-stats/internal/testenv"
)

// fixedNow is a Sunday.
var fixedNow = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
var currentWindow = newWindow(fixedNow, 0, DefaultDays)

func mustLoadLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	assert.NoError(t, err, "LoadLocation(%q)", name)
	return loc
}

func initRepo(t *testing.T) (string, *git.Repository) {
	t.Helper()
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	assert.NoError(t, err, "PlainInit")
	return dir, repo
}

func commitAs(t *testing.T, repo *git.Repository, email string, when time.Time) {
	t.Helper()
	commitWithDates(t, repo, email, when, when)
}

func commitWithDates(t *testing.T, repo *git.Repository, email string, authored, committed time.Time) {
	t.Helper()
	wt, err := repo.Worktree()
	assert.NoError(t, err, "Worktree")
	_, err = wt.Commit("commit", &git.CommitOptions{
		Author:            &object.Signature{Name: "tester", Email: email, When: authored},
		Committer:         &object.Signature{Name: "tester", Email: email, When: committed},
		AllowEmptyCommits: true,
	})
	assert.NoError(t, err, "Commit")
}

// commitWithParents commits as me@example.com and returns the hash. It also
// moves the current branch, even when parents are given.
func commitWithParents(t *testing.T, repo *git.Repository, message string, parents ...plumbing.Hash) plumbing.Hash {
	t.Helper()
	wt, err := repo.Worktree()
	assert.NoError(t, err, "Worktree")
	sig := &object.Signature{Name: "tester", Email: "me@example.com", When: fixedNow.Add(-time.Hour)}
	hash, err := wt.Commit(message, &git.CommitOptions{
		Author:            sig,
		Committer:         sig,
		Parents:           parents,
		AllowEmptyCommits: true,
	})
	assert.NoError(t, err, "Commit")
	return hash
}

func setRef(t *testing.T, repo *git.Repository, name string, hash plumbing.Hash) {
	t.Helper()
	ref := plumbing.NewHashReference(plumbing.ReferenceName(name), hash)
	assert.NoError(t, repo.Storer.SetReference(ref), "SetReference(%q)", name)
}

func currentBranch(t *testing.T, repo *git.Repository) string {
	t.Helper()
	head, err := repo.Head()
	assert.NoError(t, err, "Head")
	return head.Name().String()
}

func TestCalcOffset(t *testing.T) {
	testCases := []struct {
		now      time.Time
		expected int
	}{
		{fixedNow, 6},
		{fixedNow.AddDate(0, 0, 1), 5},
		{fixedNow.AddDate(0, 0, 2), 4},
		{fixedNow.AddDate(0, 0, 3), 3},
		{fixedNow.AddDate(0, 0, 4), 2},
		{fixedNow.AddDate(0, 0, 5), 1},
		{fixedNow.AddDate(0, 0, 6), 0},
	}

	for _, c := range testCases {
		t.Run(c.now.Weekday().String(), func(t *testing.T) {
			assert.Equal(t, calcOffset(c.now), c.expected)
		})
	}
}

func TestCountDaysSinceDate(t *testing.T) {
	kolkata := mustLoadLocation(t, "Asia/Kolkata")
	newYork := mustLoadLocation(t, "America/New_York")

	testCases := []struct {
		name     string
		date     time.Time
		now      time.Time
		expected int
	}{
		{name: "today", date: fixedNow, now: fixedNow, expected: 0},
		{name: "earlier today", date: getBeginningOfDay(fixedNow), now: fixedNow, expected: 0},
		{name: "yesterday", date: fixedNow.AddDate(0, 0, -1), now: fixedNow, expected: 1},
		{name: "183 days ago", date: fixedNow.AddDate(0, 0, -183), now: fixedNow, expected: 183},
		{name: "184 days ago", date: fixedNow.AddDate(0, 0, -184), now: fixedNow, expected: outOfRange},
		{name: "future date", date: fixedNow.AddDate(0, 0, 3), now: fixedNow, expected: 0},
		{
			// 2026-12-20 03:00 IST is 2026-12-19 21:30 UTC, i.e. yesterday in now's zone.
			name:     "different timezone",
			date:     time.Date(2026, 12, 20, 3, 0, 0, 0, kolkata),
			now:      fixedNow,
			expected: 1,
		},
		{
			// DST starts 2026-03-08 in New York (a 23-hour day).
			name:     "DST spring forward America/New_York",
			date:     time.Date(2026, 3, 7, 12, 0, 0, 0, newYork),
			now:      time.Date(2026, 3, 10, 12, 0, 0, 0, newYork),
			expected: 3,
		},
		{
			// DST ends 2026-11-01 in New York (a 25-hour day).
			name:     "DST fall back America/New_York",
			date:     time.Date(2026, 10, 31, 23, 30, 0, 0, newYork),
			now:      time.Date(2026, 11, 2, 0, 15, 0, 0, newYork),
			expected: 2,
		},
	}

	for _, c := range testCases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, countDaysSinceDate(c.date, c.now, DefaultDays-1), c.expected)
		})
	}
}

func TestBuildCols(t *testing.T) {
	commits := make(map[int]int, DefaultDays)
	for k := range DefaultDays {
		commits[k] = k + 1
	}

	cols := buildCols(commits)

	assert.RequireEqual(t, len(cols), weeksPerPage+1, "weeks")
	for k, count := range commits {
		assert.Equal(t, cols[k/7][k%7], count, "cols[%d][%d]", k/7, k%7)
	}

	t.Run("trailing partial week", func(t *testing.T) {
		assert.Equal(t, cols[weeksPerPage], column{183, 184, 0, 0, 0, 0, 0})
	})

	t.Run("empty map", func(t *testing.T) {
		assert.MapEqual(t, buildCols(map[int]int{}), map[int]column{})
	})
}

func TestPrintCell(t *testing.T) {
	const (
		reset   = "\033[0m"
		none    = "\033[0;37;30m"
		low     = "\033[1;30;47m"
		medium  = "\033[1;30;43m"
		high    = "\033[1;30;42m"
		todayEs = "\033[1;37;45m"
	)

	testCases := []struct {
		name     string
		val      int
		today    bool
		expected string
	}{
		{name: "zero", val: 0, expected: none + "  - " + reset},
		{name: "one", val: 1, expected: low + "  1 " + reset},
		{name: "four", val: 4, expected: low + "  4 " + reset},
		{name: "five", val: 5, expected: medium + "  5 " + reset},
		{name: "nine", val: 9, expected: medium + "  9 " + reset},
		{name: "ten", val: 10, expected: high + " 10 " + reset},
		{name: "ninety nine", val: 99, expected: high + " 99 " + reset},
		{name: "hundred", val: 100, expected: high + "100 " + reset},
		{name: "thousand", val: 1234, expected: high + "1234 " + reset},
		{name: "today zero", val: 0, today: true, expected: todayEs + "  - " + reset},
		{name: "today non-zero", val: 7, today: true, expected: todayEs + "  7 " + reset},
		{name: "today hundred", val: 150, today: true, expected: todayEs + "150 " + reset},
	}

	for _, c := range testCases {
		t.Run(c.name, func(t *testing.T) {
			out := &bytes.Buffer{}
			printCell(out, c.val, c.today, defaultPalette(t))
			assert.Equal(t, out.String(), c.expected)
		})
	}
}

func TestPopulateCommits(t *testing.T) {
	const target = "me@example.com"
	set := map[string]struct{}{target: {}}

	t.Run("not a repo", func(t *testing.T) {
		_, err := populateCommits(set, t.TempDir(), currentWindow, false, memoryCache(t))
		assert.Error(t, err)
	})

	t.Run("empty repo", func(t *testing.T) {
		dir, _ := initRepo(t)

		commits, err := populateCommits(set, dir, currentWindow, false, memoryCache(t))
		assert.ErrorIs(t, err, errEmptyRepo)
		assert.MapEqual(t, countByDay(commits), map[int]int{})
	})

	t.Run("mixed commits", func(t *testing.T) {
		dir, repo := initRepo(t)

		const daysAgoInRange = 2
		// 186 days ago passes the Log "Since" window (183+7 days) but is past
		// the 183-day heatmap, so it exercises the outOfRange branch.
		commitAs(t, repo, target, fixedNow.AddDate(0, 0, -200))
		commitAs(t, repo, target, fixedNow.AddDate(0, 0, -186))
		commitAs(t, repo, "other@example.com", fixedNow.AddDate(0, 0, -1))
		commitAs(t, repo, target, fixedNow.AddDate(0, 0, -daysAgoInRange))

		commits, err := populateCommits(set, dir, currentWindow, false, memoryCache(t))
		assert.NoError(t, err)
		assert.MapEqual(t, countByDay(commits), map[int]int{daysAgoInRange + calcOffset(fixedNow): 1})
	})

	t.Run("counts several commits on one day", func(t *testing.T) {
		dir, repo := initRepo(t)
		commitAs(t, repo, target, fixedNow.Add(-2*time.Hour))
		commitAs(t, repo, target, fixedNow.Add(-1*time.Hour))

		key := calcOffset(fixedNow)
		commits, err := populateCommits(set, dir, currentWindow, false, memoryCache(t))
		assert.NoError(t, err)
		assert.MapEqual(t, countByDay(commits), map[int]int{key: 2})
	})
}

func TestGetCommitsFromRepositoriesBy(t *testing.T) {
	target := []string{"me@example.com", "me@EXAMPLE.com", "you@other.com"}
	dir, repo := initRepo(t)
	for _, email := range target {
		commitAs(t, repo, email, fixedNow.AddDate(0, 0, -1))
	}

	repos := []string{dir, t.TempDir(), dir}
	total := getCommitsFromRepositoriesBy([]string{"ME@example.com"}, repos, currentWindow, false, "")
	got, counts := total.daily, total.repos

	want := make(map[int]int, DefaultDays)
	for k := range DefaultDays {
		want[k] = 0
	}
	want[1+calcOffset(fixedNow)] = 2

	assert.SliceEqual(t, counts, []int{2, 0, 0})
	assert.MapEqual(t, got, want)
}

func TestPrintDayCol(t *testing.T) {
	want := map[int]string{0: "     ", 1: " Fri ", 2: "     ", 3: " Wed ", 4: "     ", 5: " Mon ", 6: "     "}
	for day, expected := range want {
		out := &bytes.Buffer{}
		printDayCol(out, day)
		assert.Equal(t, out.String(), expected, "day %d", day)
	}
}

func TestStats(t *testing.T) {
	const todayEscape = "\033[1;37;45m"

	out := &bytes.Buffer{}
	opts := Options{Back: 0, Days: DefaultDays, AllBranches: false, Palette: defaultPalette(t)}
	Stats([]string{"me@example.com"}, nil, fixedNow, opts, out)

	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	assert.RequireEqual(t, len(lines), 10, "lines (month header + 7 weekdays + blank + summary)")

	header := lines[0]
	last := -1
	for _, m := range []string{"Jul", "Aug", "Sep", "Oct", "Nov", "Dec"} {
		i := strings.Index(header, m)
		assert.True(t, i > last, "month %s missing or out of order in header %q", m, header)
		last = i
	}

	assert.Equal(t, strings.Count(out.String(), todayEscape), 1, "highlighted today cells")
	// fixedNow is a Sunday (offset 6), so today sits in the first weekday row.
	assert.Contains(t, lines[1], todayEscape, "Sunday row")
}

func TestNewWindow(t *testing.T) {
	for back, end := range []string{"2026-12-20", "2026-06-21", "2025-12-21"} {
		got := newWindow(fixedNow, back, DefaultDays)
		assert.Equal(t, got.end.Format(time.DateOnly), end, "back %d", back)
		assert.Equal(t, got.end.Weekday(), fixedNow.Weekday(), "back %d", back)
		assert.Equal(t, got.current, back == 0, "back %d", back)
		assert.Equal(t, got.days, DefaultDays, "back %d", back)
	}
}

func TestPopulateCommitPages(t *testing.T) {
	const target = "me@example.com"
	set := map[string]struct{}{target: {}}
	offset := calcOffset(fixedNow)

	testCases := []struct {
		name          string
		authoredAgo   int
		committedAgo  int
		daysBeforeEnd map[int]int // page -> days before that page's end
	}{
		{"recent", 10, 10, map[int]int{0: 10}},
		{"one page back", 200, 200, map[int]int{1: 18}},
		{"two pages back", 400, 400, map[int]int{2: 36}},
		{"last day before the overlap", 181, 181, map[int]int{0: 181}},
		{"overlap", 182, 182, map[int]int{0: 182, 1: 0}},
		{"first day after the overlap", 184, 184, map[int]int{1: 2}},
		{"rebased later", 200, 1, map[int]int{1: 18}},
	}

	for _, c := range testCases {
		t.Run(c.name, func(t *testing.T) {
			dir, repo := initRepo(t)
			commitWithDates(t, repo, target, fixedNow.AddDate(0, 0, -c.authoredAgo), fixedNow.AddDate(0, 0, -c.committedAgo))

			for back := range 3 {
				want := map[int]int{}
				if days, ok := c.daysBeforeEnd[back]; ok {
					want[days+offset] = 1
				}
				got, err := populateCommits(set, dir, newWindow(fixedNow, back, DefaultDays), false, memoryCache(t))
				assert.NoError(t, err)
				assert.MapEqual(t, countByDay(got), want, "back %d", back)
			}
		})
	}
}

func TestStatsOlderPage(t *testing.T) {
	out := &bytes.Buffer{}
	opts := Options{Days: DefaultDays, Back: 1, AllBranches: false, Palette: defaultPalette(t)}
	Stats([]string{"me@example.com"}, nil, fixedNow, opts, out)

	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	assert.RequireEqual(t, len(lines), 11, "lines (date range + month header + 7 weekdays + blank + summary)")
	assert.Equal(t, lines[0], "2025-12-20 to 2026-06-21")
	assert.SliceEqual(t, strings.Fields(lines[1]), []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun"})
	assert.Equal(t, strings.Count(out.String(), "\033[1;37;45m"), 0, "highlighted today cells")
}

func TestGetCommitsKeepsOldestDays(t *testing.T) {
	const target = "me@example.com"
	dir, repo := initRepo(t)
	commitAs(t, repo, target, fixedNow.AddDate(0, 0, -(DefaultDays-1)))

	got := getCommitsFromRepositoriesBy([]string{target}, []string{dir}, currentWindow, false, "").daily
	assert.Equal(t, got[DefaultDays-1+calcOffset(fixedNow)], 1)
}

func TestPartialHistoryIsCounted(t *testing.T) {
	const target = "me@example.com"
	dir, repo := initRepo(t)
	commitAs(t, repo, target, fixedNow.AddDate(0, 0, -3))
	older, err := repo.Head()
	assert.NoError(t, err, "Head")
	commitAs(t, repo, target, fixedNow.AddDate(0, 0, -1))

	hash := older.Hash().String()
	assert.NoError(t, os.Remove(filepath.Join(dir, ".git", "objects", hash[:2], hash[2:])))

	key := 1 + calcOffset(fixedNow)
	commits, err := populateCommits(map[string]struct{}{target: {}}, dir, currentWindow, false, memoryCache(t))
	assert.Error(t, err)
	assert.MapEqual(t, countByDay(commits), map[int]int{key: 1})

	total := getCommitsFromRepositoriesBy([]string{target}, []string{dir}, currentWindow, false, "")
	got, counts := total.daily, total.repos
	assert.Equal(t, got[key], 1)
	assert.SliceEqual(t, counts, []int{1})
}

func TestGetCommitsFromManyRepositories(t *testing.T) {
	const target = "me@example.com"
	offset := calcOffset(fixedNow)
	want := initialCommitMap(DefaultDays - 1)

	var repos []string
	for i := range 4*maxScanWorkers + 1 {
		dir, repo := initRepo(t)
		for range i%3 + 1 {
			commitAs(t, repo, target, fixedNow.AddDate(0, 0, -(i%5)).Add(-time.Duration(i)*time.Second))
			want[i%5+offset]++
		}
		repos = append(repos, dir)
	}

	got := getCommitsFromRepositoriesBy([]string{target}, repos, currentWindow, false, "").daily
	assert.MapEqual(t, got, want)
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })

	logs := &bytes.Buffer{}
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
	return logs
}

func TestWarningsFollowRepoOrder(t *testing.T) {
	logs := captureLogs(t)

	var repos, want []string
	for i := range 20 {
		if i%2 == 0 {
			dir, _ := initRepo(t)
			repos = append(repos, dir)
			want = append(want, "Repo is empty "+testenv.LogText(dir))
		} else {
			dir := t.TempDir()
			repos = append(repos, dir)
			want = append(want, "Could not access repo "+testenv.LogText(dir))
		}
	}

	getCommitsFromRepositoriesBy([]string{"me@example.com"}, repos, currentWindow, false, "")

	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	assert.RequireEqual(t, len(lines), len(want), "warnings")
	for i, line := range lines {
		assert.Contains(t, line, want[i])
	}
}

func BenchmarkGetCommits(b *testing.B) {
	const target = "me@example.com"
	const repoCount, commitsPerRepo = 16, 300

	var repos []string
	for i := range repoCount {
		dir := b.TempDir()
		repo, err := git.PlainInit(dir, false)
		if err != nil {
			b.Fatal(err)
		}
		wt, err := repo.Worktree()
		if err != nil {
			b.Fatal(err)
		}
		for j := range commitsPerRepo {
			when := fixedNow.Add(-time.Duration(commitsPerRepo-j) * time.Hour)
			sig := &object.Signature{Name: "tester", Email: target, When: when}
			if _, err := wt.Commit(fmt.Sprintf("commit %d-%d", i, j), &git.CommitOptions{
				Author:            sig,
				Committer:         sig,
				AllowEmptyCommits: true,
			}); err != nil {
				b.Fatal(err)
			}
		}
		repos = append(repos, dir)
	}

	for b.Loop() {
		getCommitsFromRepositoriesBy([]string{target}, repos, currentWindow, false, "")
	}
}

func TestWindowColumns(t *testing.T) {
	sunday, saturday := fixedNow, fixedNow.AddDate(0, 0, -1)

	for _, c := range []struct {
		now        time.Time
		days, want int
	}{
		{sunday, 1, 1},
		{sunday, 7, 2},
		{sunday, DefaultDays, 28},
		{sunday, MaxDays, 54},
		{saturday, 1, 1},
		{saturday, 7, 1},
		{saturday, 8, 2},
		{saturday, DefaultDays, 27},
		{saturday, MaxDays, 53},
	} {
		w := newWindow(c.now, 0, c.days)
		assert.Equal(t, w.columns(), c.want, "%s, %d days", c.now.Weekday(), c.days)
	}
}

func TestPopulateCommitsHonoursDays(t *testing.T) {
	const target = "me@example.com"
	set := map[string]struct{}{target: {}}
	offset := calcOffset(fixedNow)

	for _, days := range []int{1, 7, DefaultDays, MaxDays} {
		t.Run(fmt.Sprintf("%d days", days), func(t *testing.T) {
			dir, repo := initRepo(t)
			commitAs(t, repo, target, fixedNow.AddDate(0, 0, -days))
			commitAs(t, repo, target, fixedNow.AddDate(0, 0, -(days-1)))

			got, err := populateCommits(set, dir, newWindow(fixedNow, 0, days), false, memoryCache(t))
			assert.NoError(t, err)
			assert.MapEqual(t, countByDay(got), map[int]int{days - 1 + offset: 1})
		})
	}
}

func TestStatsGrid(t *testing.T) {
	const target = "me@example.com"
	const reset = "\033[0m"
	const todayEscape = "\033[1;37;45m"
	const oldestCell = "\033[1;30;43m  7 " + reset

	for _, c := range []struct {
		now     time.Time
		columns map[int]int
	}{
		{fixedNow, map[int]int{1: 1, 7: 2, DefaultDays: 28, MaxDays: 54}},
		{fixedNow.AddDate(0, 0, -1), map[int]int{1: 1, 7: 1, DefaultDays: 27, MaxDays: 53}},
	} {
		now := c.now
		for days, columns := range c.columns {
			t.Run(fmt.Sprintf("%s %d days", now.Weekday(), days), func(t *testing.T) {
				dir, repo := initRepo(t)
				for range 7 {
					commitAs(t, repo, target, now.AddDate(0, 0, -(days-1)))
				}

				out := &bytes.Buffer{}
				opts := Options{Days: days, Back: 0, AllBranches: false, Palette: defaultPalette(t)}
				Stats([]string{target}, []string{dir}, now, opts, out)

				lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
				if days != DefaultDays {
					start := now.AddDate(0, 0, -(days - 1))
					assert.Equal(t, lines[0], start.Format(time.DateOnly)+" to "+now.Format(time.DateOnly))
					lines = lines[1:]
				}

				assert.RequireEqual(t, len(lines), 12, "lines (month header + 7 weekdays + blank + 3 summary)")
				for _, row := range lines[1:8] {
					assert.Equal(t, strings.Count(row, reset), columns, "cells in row %q", row)
				}

				assert.Equal(t, strings.Count(out.String(), todayEscape), 1, "highlighted today cells")
				if days > 1 {
					assert.Equal(t, strings.Count(out.String(), oldestCell), 1, "oldest day cells")
				}
			})
		}
	}
}

func TestSharedCommitsAreCountedOnce(t *testing.T) {
	const target = "me@example.com"
	dirA, repoA := initRepo(t)
	dirB, repoB := initRepo(t)

	// Identical arguments in two new repositories give the same commit hash.
	commitAs(t, repoA, target, fixedNow.AddDate(0, 0, -3))
	commitAs(t, repoB, target, fixedNow.AddDate(0, 0, -3))
	headA, err := repoA.Head()
	assert.NoError(t, err, "Head")
	headB, err := repoB.Head()
	assert.NoError(t, err, "Head")
	assert.RequireEqual(t, headA.Hash(), headB.Hash(), "shared commit")

	commitAs(t, repoA, target, fixedNow.AddDate(0, 0, -2))
	commitAs(t, repoB, target, fixedNow.AddDate(0, 0, -1))

	want := initialCommitMap(DefaultDays - 1)
	offset := calcOffset(fixedNow)
	for _, daysAgo := range []int{1, 2, 3} {
		want[daysAgo+offset] = 1
	}

	for _, repos := range [][]string{{dirA, dirB}, {dirB, dirA}} {
		total := getCommitsFromRepositoriesBy([]string{target}, repos, currentWindow, false, "")
		got, counts := total.daily, total.repos
		assert.MapEqual(t, got, want)
		assert.SliceEqual(t, counts, []int{2, 1})
	}
}

func countByDay(commits map[plumbing.Hash]slot) map[int]int {
	days := make(map[int]int)
	for _, s := range commits {
		days[s.day]++
	}
	return days
}

func TestPopulateCommitsAllBranches(t *testing.T) {
	set := map[string]struct{}{"me@example.com": {}}

	testCases := []struct {
		name    string
		setup   func(t *testing.T, repo *git.Repository)
		off, on int
		offErr  error
		onErr   error
	}{
		{
			// The merge's first parent is already visited through HEAD, so
			// f1 is only found if the walk carries on to the second parent.
			name: "merge on a remote branch",
			setup: func(t *testing.T, repo *git.Repository) {
				base := commitWithParents(t, repo, "base")
				branch := currentBranch(t, repo)
				f1 := commitWithParents(t, repo, "f1", base)
				m1 := commitWithParents(t, repo, "m1", base)
				merge := commitWithParents(t, repo, "merge", m1, f1)
				setRef(t, repo, branch, m1)
				setRef(t, repo, "refs/remotes/origin/dev", merge)
			},
			off: 2,
			on:  4,
		},
		{
			name: "stash, tag and note are ignored",
			setup: func(t *testing.T, repo *git.Repository) {
				base := commitWithParents(t, repo, "base")
				branch := currentBranch(t, repo)
				extra := commitWithParents(t, repo, "extra", base)
				setRef(t, repo, branch, base)
				setRef(t, repo, "refs/stash", extra)
				setRef(t, repo, "refs/tags/v1", extra)
				setRef(t, repo, "refs/notes/commits", extra)
			},
			off: 1,
			on:  1,
		},
		{
			name: "detached HEAD",
			setup: func(t *testing.T, repo *git.Repository) {
				base := commitWithParents(t, repo, "base")
				branch := currentBranch(t, repo)
				detached := commitWithParents(t, repo, "detached", base)
				setRef(t, repo, branch, base)
				setRef(t, repo, "HEAD", detached)
			},
			off: 2,
			on:  2,
		},
		{
			name: "unborn HEAD",
			setup: func(t *testing.T, repo *git.Repository) {
				commitWithParents(t, repo, "base")
				head := plumbing.NewSymbolicReference(plumbing.HEAD, "refs/heads/new")
				assert.NoError(t, repo.Storer.SetReference(head), "SetReference")
			},
			off:    0,
			on:     1,
			offErr: errEmptyRepo,
		},
		{
			name: "symbolic origin/HEAD is skipped",
			setup: func(t *testing.T, repo *git.Repository) {
				base := commitWithParents(t, repo, "base")
				setRef(t, repo, "refs/remotes/origin/main", base)
				originHead := plumbing.NewSymbolicReference("refs/remotes/origin/HEAD", "refs/remotes/origin/main")
				assert.NoError(t, repo.Storer.SetReference(originHead), "SetReference")
			},
			off: 1,
			on:  1,
		},
		{
			name:   "empty repo",
			setup:  func(*testing.T, *git.Repository) {},
			offErr: errEmptyRepo,
			onErr:  errEmptyRepo,
		},
	}

	for _, c := range testCases {
		t.Run(c.name, func(t *testing.T) {
			dir, repo := initRepo(t)
			c.setup(t, repo)

			off, err := populateCommits(set, dir, currentWindow, false, memoryCache(t))
			assert.ErrorIs(t, err, c.offErr, "flag off")
			assert.Equal(t, len(off), c.off, "flag off")

			on, err := populateCommits(set, dir, currentWindow, true, memoryCache(t))
			assert.ErrorIs(t, err, c.onErr, "flag on")
			assert.Equal(t, len(on), c.on, "flag on")
		})
	}
}

func TestBrokenBranchDoesNotHideOthers(t *testing.T) {
	dir, repo := initRepo(t)
	base := commitWithParents(t, repo, "base")
	branch := currentBranch(t, repo)
	bad := commitWithParents(t, repo, "bad", base)
	good := commitWithParents(t, repo, "good", base)
	setRef(t, repo, branch, base)
	setRef(t, repo, "refs/heads/a-bad", bad)
	setRef(t, repo, "refs/heads/z-good", good)

	hash := bad.String()
	assert.NoError(t, os.Remove(filepath.Join(dir, ".git", "objects", hash[:2], hash[2:])))

	commits, err := populateCommits(map[string]struct{}{"me@example.com": {}}, dir, currentWindow, true, memoryCache(t))
	assert.ErrorIs(t, err, plumbing.ErrObjectNotFound)
	assert.Equal(t, len(commits), 2, "base and good")
}

func TestSymlinkedRepositoryIsCounted(t *testing.T) {
	const target = "me@example.com"
	dir, repo := initRepo(t)
	commitAs(t, repo, target, fixedNow.Add(-time.Hour))

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}

	got, err := populateCommits(map[string]struct{}{target: {}}, link, currentWindow, false, memoryCache(t))
	assert.NoError(t, err)
	assert.Equal(t, len(got), 1, "commits")
}

func addWorktree(t *testing.T, dir, branch string) string {
	t.Helper()
	worktree := t.TempDir()
	admin := filepath.Join(dir, ".git", "worktrees", branch)
	assert.NoError(t, os.MkdirAll(admin, 0755))
	for path, content := range map[string]string{
		filepath.Join(admin, "HEAD"):      "ref: refs/heads/" + branch + "\n",
		filepath.Join(admin, "commondir"): "../..\n",
		filepath.Join(admin, "gitdir"):    filepath.Join(worktree, ".git") + "\n",
		filepath.Join(worktree, ".git"):   "gitdir: " + admin + "\n",
	} {
		assert.NoError(t, os.WriteFile(path, []byte(content), 0600))
	}
	return worktree
}

func TestWorktreeBranchIsCounted(t *testing.T) {
	dir, repo := initRepo(t)
	base := commitWithParents(t, repo, "base")
	branch := currentBranch(t, repo)
	feature := commitWithParents(t, repo, "feature", base)
	setRef(t, repo, branch, base)
	setRef(t, repo, "refs/heads/feature", feature)

	worktree := addWorktree(t, dir, "feature")

	emails := map[string]struct{}{"me@example.com": {}}
	main, err := populateCommits(emails, dir, currentWindow, false, memoryCache(t))
	assert.NoError(t, err)
	assert.Equal(t, len(main), 1, "main checkout: base")

	linked, err := populateCommits(emails, worktree, currentWindow, false, memoryCache(t))
	assert.NoError(t, err)
	assert.Equal(t, len(linked), 2, "worktree: base and feature")

	commits := getCommitsFromRepositoriesBy([]string{"me@example.com"}, []string{dir, worktree}, currentWindow, false, "").daily
	total := 0
	for _, count := range commits {
		total += count
	}
	assert.Equal(t, total, 2, "shared commit counted once")
}

func TestMissingParentDoesNotHideSiblings(t *testing.T) {
	dir, repo := initRepo(t)
	base := commitWithParents(t, repo, "base")
	bad := commitWithParents(t, repo, "bad", base)
	good := commitWithParents(t, repo, "good", base)
	commitWithParents(t, repo, "merge", bad, good)

	hash := bad.String()
	assert.NoError(t, os.Remove(filepath.Join(dir, ".git", "objects", hash[:2], hash[2:])))

	commits, err := populateCommits(map[string]struct{}{"me@example.com": {}}, dir, currentWindow, false, memoryCache(t))
	assert.ErrorIs(t, err, plumbing.ErrObjectNotFound)
	assert.Equal(t, len(commits), 3, "merge, good and base")
}

func TestHourlyTotals(t *testing.T) {
	const target = "me@example.com"

	for _, c := range []struct {
		name string
		zone string
		when []time.Time
		want map[int]int
	}{
		{"UTC", "UTC", []time.Time{fixedNow, fixedNow.Add(-time.Hour), fixedNow.AddDate(0, 0, -1)}, map[int]int{11: 1, 12: 2}},
		{"half-hour zone", "Asia/Kolkata", []time.Time{time.Date(2026, 12, 18, 20, 45, 0, 0, time.UTC)}, map[int]int{2: 1}},
		// 01:00 to 02:00 happens twice on 2026-11-01 in New York.
		{"clocks go back", "America/New_York", []time.Time{
			time.Date(2026, 11, 1, 5, 30, 0, 0, time.UTC),
			time.Date(2026, 11, 1, 6, 30, 0, 0, time.UTC),
		}, map[int]int{1: 2}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dirA, repoA := initRepo(t)
			dirB, repoB := initRepo(t)
			// The same commits are in both, so each counts once. They were rebased
			// three hours later, which must not change the hour.
			for _, when := range c.when {
				commitWithDates(t, repoA, target, when, when.Add(3*time.Hour))
				commitWithDates(t, repoB, target, when, when.Add(3*time.Hour))
			}

			w := newWindow(fixedNow.In(mustLoadLocation(t, c.zone)), 0, DefaultDays)
			total := getCommitsFromRepositoriesBy([]string{target}, []string{dirA, dirB}, w, false, "")

			var want [24]int
			for hour, count := range c.want {
				want[hour] = count
			}
			assert.Equal(t, total.hourly, want)
		})
	}
}
