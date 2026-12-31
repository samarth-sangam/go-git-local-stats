package stat

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/samarth-sangam/go-git-local-stats/internal/color"
	"github.com/samarth-sangam/go-git-local-stats/internal/commitcache"
	"github.com/samarth-sangam/go-git-local-stats/internal/gitrepo"
	"golang.org/x/sync/errgroup"
)

const (
	// DefaultDays is the heatmap length in days, counting the end day itself.
	DefaultDays                    = 184
	MaxDays                        = 366
	outOfRange                     = 99999
	weeksPerPage                   = 26
	numberOfDaysInAWeekZeroIndexed = 6
	daysPerPage                    = weeksPerPage * 7
	maxScanWorkers                 = 4
	dayLabelWidth                  = 5
	cellWidth                      = 4
)

var errEmptyRepo = errors.New("repo is empty")

type Options struct {
	Back, Days  int
	AllBranches bool
	JSON        bool
	SVG         bool // needs a Palette
	Palette     *color.Palette
	Width       int
	CacheDir    string
	ByWeekday   bool
	ByHour      bool
	ByRepo      bool
}

type column [7]int

type slot struct {
	day, hour int
}

type totals struct {
	daily  map[int]int
	hourly [24]int
	repos  []int
}

type window struct {
	end     time.Time
	current bool
	days    int
}

type repoResult struct {
	commits  map[plumbing.Hash]slot
	err      error
	cacheErr error
}

func (w window) oldestDay() int {
	return w.days - 1
}

func (w window) columns() int {
	return (w.oldestDay()+calcOffset(w.end))/7 + 1
}

func (w window) width() int {
	return dayLabelWidth + w.columns()*cellWidth
}

func (w window) fit(width int) window {
	if width <= 0 || w.width() <= width {
		return w
	}

	columns := max(1, (width-dayLabelWidth)/cellWidth)
	w.days = min(w.days, columns*7-calcOffset(w.end))
	return w
}

func newWindow(now time.Time, back, days int) window {
	return window{end: now.AddDate(0, 0, -back*daysPerPage), current: back == 0, days: days}
}

func calcOffset(now time.Time) int {
	return numberOfDaysInAWeekZeroIndexed - int(now.Weekday())
}

func getBeginningOfDay(t time.Time) time.Time {
	year, month, day := t.Date()
	startOfDay := time.Date(year, month, day, 0, 0, 0, 0, t.Location())
	return startOfDay
}

func countDaysSinceDate(date, now time.Time, maxDays int) int {
	days := 0
	now = getBeginningOfDay(now)
	date = getBeginningOfDay(date.In(now.Location()))
	for date.Before(now) {
		date = date.AddDate(0, 0, 1)
		days++
		if days > maxDays {
			return outOfRange
		}
	}

	return days
}

func branchTips(repo *git.Repository, allBranches bool) ([]plumbing.Hash, error) {
	var tips []plumbing.Hash

	head, err := repo.Head()
	switch {
	case err == nil:
		tips = append(tips, head.Hash())
	case !errors.Is(err, plumbing.ErrReferenceNotFound):
		return nil, err
	}

	if allBranches {
		iterator, err := repo.References()
		if err != nil {
			return nil, err
		}
		defer iterator.Close()

		err = iterator.ForEach(func(ref *plumbing.Reference) error {
			if ref.Type() != plumbing.HashReference {
				return nil
			}

			if ref.Name().IsBranch() || ref.Name().IsRemote() {
				tips = append(tips, ref.Hash())
			}

			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	if len(tips) == 0 {
		return nil, errEmptyRepo
	}

	return tips, nil
}

func loadCommit(repo *git.Repository, cache *commitcache.Cache, hash plumbing.Hash) (commitcache.Commit, error) {
	if commit, ok := cache.Get(hash); ok {
		return commit, nil
	}

	object, err := repo.CommitObject(hash)
	if err != nil {
		return commitcache.Commit{}, err
	}

	commit := commitcache.Commit{
		Parents:   object.ParentHashes,
		Email:     strings.ToLower(object.Author.Email),
		Author:    object.Author.When.Unix(),
		Committer: object.Committer.When.Unix(),
	}
	cache.Put(hash, commit)
	return commit, nil
}

func walk(repo *git.Repository, cache *commitcache.Cache, tips []plumbing.Hash, visit func(plumbing.Hash, commitcache.Commit)) error {
	shallow, err := repo.Storer.Shallow()
	if err != nil {
		return fmt.Errorf("read shallow commits: %w", err)
	}
	boundary := make(map[plumbing.Hash]struct{}, len(shallow))
	for _, hash := range shallow {
		boundary[hash] = struct{}{}
	}

	var firstErr error
	seen := make(map[plumbing.Hash]struct{})
	stack := slices.Clone(tips)

	for len(stack) > 0 {
		hash := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		if _, ok := seen[hash]; ok {
			continue
		}
		seen[hash] = struct{}{}

		commit, err := loadCommit(repo, cache, hash)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}

		visit(hash, commit)

		// The cache keeps the real parents, so a later unshallow is noticed.
		if _, ok := boundary[hash]; ok {
			continue
		}
		stack = append(stack, commit.Parents...)
	}

	return firstErr
}

func populateCommits(lowercaseEmailsSet map[string]struct{}, repoPath string, w window, allBranches bool, cache *commitcache.Cache) (map[plumbing.Hash]slot, error) {
	repo, err := gitrepo.Open(repoPath)
	if err != nil {
		return nil, err
	}
	defer repo.Close()

	tips, err := branchTips(repo, allBranches)
	if err != nil {
		return nil, err
	}

	commits := make(map[plumbing.Hash]slot)
	since := getBeginningOfDay(w.end).AddDate(0, 0, -(w.oldestDay() + 7))
	offset := calcOffset(w.end)
	endDay := getBeginningOfDay(w.end)

	err = walk(repo, cache, tips, func(hash plumbing.Hash, c commitcache.Commit) {
		if time.Unix(c.Committer, 0).Before(since) {
			return
		}

		if _, ok := lowercaseEmailsSet[c.Email]; !ok {
			return
		}

		authored := time.Unix(c.Author, 0).In(w.end.Location())
		if !w.current && getBeginningOfDay(authored).After(endDay) {
			return
		}

		daysAgo := countDaysSinceDate(authored, w.end, w.oldestDay())
		if daysAgo == outOfRange {
			return
		}

		commits[hash] = slot{day: daysAgo + offset, hour: authored.Hour()}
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

func mergeCommits(total *totals, seen map[plumbing.Hash]struct{}, repo map[plumbing.Hash]slot) int {
	added := 0
	for hash, s := range repo {
		if _, ok := seen[hash]; ok {
			continue
		}
		seen[hash] = struct{}{}
		total.daily[s.day]++
		total.hourly[s.hour]++
		added++
	}

	return added
}

func getCommitsFromRepositoriesBy(emails []string, repos []string, w window, allBranches bool, cacheDir string) totals {
	lowercaseEmailsSet := make(map[string]struct{}, len(emails))
	for _, email := range emails {
		lowercaseEmailsSet[strings.ToLower(email)] = struct{}{}
	}

	results := make([]repoResult, len(repos))

	var group errgroup.Group
	group.SetLimit(maxScanWorkers)
	for i, path := range repos {
		group.Go(func() error {
			cache, openErr := commitcache.Open(cacheDir, path)
			commits, err := populateCommits(lowercaseEmailsSet, path, w, allBranches, cache)
			results[i] = repoResult{commits: commits, err: err, cacheErr: errors.Join(openErr, cache.Save())}
			return nil
		})
	}
	_ = group.Wait()

	total := totals{daily: initialCommitMap(w.oldestDay()), repos: make([]int, len(repos))}
	seen := make(map[plumbing.Hash]struct{})

	for i, result := range results {
		if result.cacheErr != nil {
			slog.Warn("Could not use the commit cache for "+repos[i], "error", result.cacheErr)
		}
		switch {
		case errors.Is(result.err, errEmptyRepo):
			slog.Warn("Repo is empty " + repos[i])
		case result.err != nil:
			slog.Warn("Could not access repo "+repos[i], "error", result.err)
		}
		total.repos[i] = mergeCommits(&total, seen, result.commits)
	}

	return total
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

func monthLabels(w window) []string {
	var labels []string
	week := getBeginningOfDay(w.end).AddDate(0, 0, -w.oldestDay())
	month := week.Month()
	for {
		label := ""
		if week.Month() != month {
			month = week.Month()
			label = month.String()[:3]
		}
		labels = append(labels, label)

		week = week.AddDate(0, 0, 7)
		if week.After(w.end) {
			return labels
		}
	}
}

func printMonths(out io.Writer, w window) {
	fmt.Fprint(out, "     ")
	for _, label := range monthLabels(w) {
		fmt.Fprintf(out, "%-4s", label)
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

func cellText(val int) string {
	switch {
	case val == 0:
		return "  - "
	case val >= 100:
		return fmt.Sprintf("%d ", val)
	case val >= 10:
		return fmt.Sprintf(" %d ", val)
	}
	return fmt.Sprintf("  %d ", val)
}

func printCell(out io.Writer, val int, today bool, palette *color.Palette) {
	text := cellText(val)
	if palette != nil {
		text = palette.Escape(val, today) + text + "\033[0m"
	}
	fmt.Fprint(out, text)
}

func printCells(out io.Writer, columns map[int]column, w window, palette *color.Palette) {
	printMonths(out, w)
	offset := calcOffset(w.end)
	last := w.columns() - 1
	for j := 6; j >= 0; j-- {
		for i := last; i >= 0; i-- {
			if i == last {
				printDayCol(out, j)
			}

			if col, ok := columns[i]; ok {
				if i == 0 && j == offset {
					printCell(out, col[j], w.current, palette)
					continue
				}

				printCell(out, col[j], false, palette)
				continue
			}
			printCell(out, 0, false, palette)
		}
		fmt.Fprintln(out, "")
	}
}

func printCommitStats(out io.Writer, commits map[int]int, w window, opts Options) {
	cols := buildCols(commits)
	if !w.current || w.days != DefaultDays {
		start := w.end.AddDate(0, 0, -w.oldestDay())
		fmt.Fprintf(out, "%s to %s\n", start.Format(time.DateOnly), w.end.Format(time.DateOnly))
	}

	view := w.fit(opts.Width)
	if view.columns() < w.columns() {
		fmt.Fprintf(out, "Showing the latest %d of %d weeks (all need %d columns)\n", view.columns(), w.columns(), w.width())
	}
	printCells(out, cols, view, opts.Palette)
}

func Stats(emails []string, repos []string, now time.Time, opts Options, out io.Writer) error {
	w := newWindow(now, opts.Back, opts.Days)
	total := getCommitsFromRepositoriesBy(emails, repos, w, opts.AllBranches, opts.CacheDir)
	commits := total.daily
	s := summarize(commits, w)
	if opts.SVG {
		return printSVG(out, commits, s, w, opts.Palette)
	}

	r := rankRepos(repos, total.repos)
	if opts.JSON {
		rep := newReport(commits, s, w)
		if opts.ByRepo {
			rep.Repositories = newJSONRepos(r)
		}

		if opts.ByHour {
			rep.Hours = newJSONHours(total.hourly)
		}

		if opts.ByWeekday {
			rep.Weekdays = newJSONWeekdays(weekdayBars(commits, w))
		}
		return printJSON(out, rep)
	}

	printCommitStats(out, commits, w, opts)
	printSummary(out, s, w)

	if opts.ByWeekday {
		printBars(out, "weekday", weekdayBars(commits, w), opts.Width)
	}

	if opts.ByHour {
		printBars(out, "hour", hourBars(total.hourly), opts.Width)
	}

	if opts.ByRepo {
		printByRepo(out, r)
	}

	return nil
}
