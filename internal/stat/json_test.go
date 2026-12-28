package stat

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
)

const jsonTarget = "me@example.com"

func statsJSON(t *testing.T, repos []string, now time.Time, opts Options) (string, report) {
	t.Helper()
	opts.JSON = true
	out := &bytes.Buffer{}
	assert.NoError(t, Stats([]string{jsonTarget}, repos, now, opts, out), "Stats")

	var r report
	assert.NoError(t, json.Unmarshal(out.Bytes(), &r), "Unmarshal")
	return out.String(), r
}

func TestStatsJSON(t *testing.T) {
	dir, repo := initRepo(t)
	commitAs(t, repo, jsonTarget, fixedNow.AddDate(0, 0, -2))
	commitAs(t, repo, jsonTarget, fixedNow.AddDate(0, 0, -2).Add(time.Hour))
	commitAs(t, repo, jsonTarget, fixedNow)

	got, _ := statsJSON(t, []string{dir}, fixedNow, Options{Days: 3})
	assert.Equal(t, got, `{
  "start": "2026-12-18",
  "end": "2026-12-20",
  "summary": {
    "commits": 3,
    "active_days": 2,
    "current_streak": 1,
    "longest_streak": 1,
    "busiest_day": {
      "date": "2026-12-18",
      "commits": 2
    }
  },
  "daily": [
    {
      "date": "2026-12-18",
      "commits": 2
    },
    {
      "date": "2026-12-19",
      "commits": 0
    },
    {
      "date": "2026-12-20",
      "commits": 1
    }
  ]
}
`)
}

func TestStatsJSONTotalsAgree(t *testing.T) {
	dirA, repoA := initRepo(t)
	dirB, repoB := initRepo(t)

	// The first commit is identical in both, so it is counted once.
	commitAs(t, repoA, jsonTarget, fixedNow.AddDate(0, 0, -5))
	commitAs(t, repoB, jsonTarget, fixedNow.AddDate(0, 0, -5))
	commitAs(t, repoB, jsonTarget, fixedNow.AddDate(0, 0, -3))
	commitAs(t, repoB, jsonTarget, fixedNow.AddDate(0, 0, -2))

	_, r := statsJSON(t, []string{dirA, dirB}, fixedNow, Options{Days: DefaultDays, ByRepo: true, ByWeekday: true, ByHour: true})

	daily := 0
	for _, day := range r.Daily {
		daily += day.Commits
	}

	weekdays := 0
	for _, day := range r.Weekdays {
		weekdays += day.Commits
	}

	hours := 0
	for _, hour := range r.Hours {
		hours += hour.Commits
	}

	assert.Equal(t, r.Summary.Commits, 3)
	assert.Equal(t, daily, 3)
	assert.Equal(t, weekdays, 3)
	assert.Equal(t, hours, 3)
	assert.SliceEqual(t, r.Repositories, []jsonRepo{{dirB, 2}, {dirA, 1}})
}

func TestStatsJSONWithoutCommits(t *testing.T) {
	for _, c := range []struct {
		name   string
		byRepo bool
	}{
		{"by repo", true},
		{"not by repo", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, r := statsJSON(t, nil, fixedNow, Options{Days: 1, ByRepo: c.byRepo})
			assert.Contains(t, got, `"busiest_day": null`)
			assert.Equal(t, r.Repositories != nil, c.byRepo, "repositories present")
		})
	}
}

func TestStatsJSONOlderPage(t *testing.T) {
	got, r := statsJSON(t, nil, fixedNow, Options{Back: 1, Days: DefaultDays})
	assert.Contains(t, got, `"current_streak": null`)
	assert.Equal(t, r.End, "2026-06-21")
}

func TestReportDates(t *testing.T) {
	// The clocks change at midnight in Havana, so 2026-03-08 has no 00:30.
	havana := time.Date(2026, 12, 26, 0, 30, 0, 0, mustLoadLocation(t, "America/Havana"))

	for _, now := range []time.Time{fixedNow, havana} {
		for _, days := range []int{1, DefaultDays, MaxDays} {
			w := newWindow(now, 0, days)
			r := newReport(nil, summary{}, w)

			assert.RequireEqual(t, len(r.Daily), days)
			assert.Equal(t, r.Daily[0].Date, r.Start)
			assert.Equal(t, r.Daily[days-1].Date, r.End)
			assert.Equal(t, r.End, now.Format(time.DateOnly))

			for i := 1; i < days; i++ {
				previous, err := time.Parse(time.DateOnly, r.Daily[i-1].Date)
				assert.NoError(t, err)
				assert.Equal(t, r.Daily[i].Date, previous.AddDate(0, 0, 1).Format(time.DateOnly))
			}
		}
	}
}

func TestPrintJSONKeepsPathsReadable(t *testing.T) {
	out := &bytes.Buffer{}
	assert.NoError(t, printJSON(out, report{Repositories: []jsonRepo{{"/git/R&D", 1}}}))
	assert.Contains(t, out.String(), `"/git/R&D"`)
}

type failingWriter struct{ err error }

func (f failingWriter) Write([]byte) (int, error) { return 0, f.err }

func TestStatsJSONReportsWriteError(t *testing.T) {
	want := errors.New("disk full")
	err := Stats(nil, nil, fixedNow, Options{Days: 1, JSON: true}, failingWriter{want})
	assert.ErrorIs(t, err, want)
}

func TestStatsJSONByWeekday(t *testing.T) {
	dir, repo := initRepo(t)
	commitAs(t, repo, jsonTarget, fixedNow)                   // Sunday
	commitAs(t, repo, jsonTarget, fixedNow.AddDate(0, 0, -1)) // Saturday

	_, r := statsJSON(t, []string{dir}, fixedNow, Options{Days: DefaultDays, ByWeekday: true})
	assert.SliceEqual(t, r.Weekdays, []jsonWeekday{
		{"Sunday", 1}, {"Monday", 0}, {"Tuesday", 0}, {"Wednesday", 0}, {"Thursday", 0}, {"Friday", 0}, {"Saturday", 1},
	})

	_, r = statsJSON(t, nil, fixedNow, Options{Days: 1, ByWeekday: true})
	assert.Equal(t, len(r.Weekdays), 7, "weekdays without commits")

	got, _ := statsJSON(t, []string{dir}, fixedNow, Options{Days: DefaultDays})
	assert.True(t, !strings.Contains(got, "weekdays"), "weekdays without the flag")
}

func TestStatsJSONByHour(t *testing.T) {
	dir, repo := initRepo(t)
	commitAs(t, repo, jsonTarget, fixedNow) // 12:00

	_, r := statsJSON(t, []string{dir}, fixedNow, Options{Days: DefaultDays, ByHour: true})
	assert.RequireEqual(t, len(r.Hours), 24)
	for hour, got := range r.Hours {
		want := jsonHour{Hour: hour}
		if hour == 12 {
			want.Commits = 1
		}
		assert.Equal(t, got, want)
	}

	_, r = statsJSON(t, nil, fixedNow, Options{Days: 1, ByHour: true})
	assert.Equal(t, len(r.Hours), 24, "hours without commits")

	got, _ := statsJSON(t, []string{dir}, fixedNow, Options{Days: DefaultDays})
	assert.True(t, !strings.Contains(got, `"hours"`), "hours without the flag")
}
