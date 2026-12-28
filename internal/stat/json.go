package stat

import (
	"encoding/json"
	"io"
	"time"
)

type dayCount struct {
	Date    string `json:"date"`
	Commits int    `json:"commits"`
}

type jsonRepo struct {
	Path    string `json:"path"`
	Commits int    `json:"commits"`
}

type jsonSummary struct {
	Commits       int       `json:"commits"`
	ActiveDays    int       `json:"active_days"`
	CurrentStreak *int      `json:"current_streak"`
	LongestStreak int       `json:"longest_streak"`
	BusiestDay    *dayCount `json:"busiest_day"`
}

type jsonHour struct {
	Hour    int `json:"hour"`
	Commits int `json:"commits"`
}

type jsonWeekday struct {
	Weekday string `json:"weekday"`
	Commits int    `json:"commits"`
}

type report struct {
	Start        string        `json:"start"`
	End          string        `json:"end"`
	Summary      jsonSummary   `json:"summary"`
	Daily        []dayCount    `json:"daily"`
	Weekdays     []jsonWeekday `json:"weekdays,omitzero"`
	Hours        []jsonHour    `json:"hours,omitzero"`
	Repositories []jsonRepo    `json:"repositories,omitzero"`
}

func dateDaysAgo(end time.Time, daysAgo int) string {
	year, month, day := end.Date()
	return time.Date(year, month, day-daysAgo, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
}

func newReport(commits map[int]int, s summary, w window) report {
	r := report{
		Start: dateDaysAgo(w.end, w.oldestDay()),
		End:   dateDaysAgo(w.end, 0),
		Summary: jsonSummary{
			Commits:       s.total,
			ActiveDays:    s.activeDays,
			LongestStreak: s.longestStreak,
		},
		Daily: make([]dayCount, 0, w.days),
	}

	if w.current {
		r.Summary.CurrentStreak = &s.currentStreak
	}

	if s.total > 0 {
		r.Summary.BusiestDay = &dayCount{
			Date:    dateDaysAgo(w.end, s.busiestDaysAgo),
			Commits: s.busiestCount,
		}
	}

	offset := calcOffset(w.end)
	for day := w.oldestDay(); day >= 0; day-- {
		r.Daily = append(r.Daily, dayCount{Date: dateDaysAgo(w.end, day), Commits: commits[day+offset]})
	}

	return r
}

func newJSONRepos(ranked []repoCount) []jsonRepo {
	repos := make([]jsonRepo, 0, len(ranked))
	for _, r := range ranked {
		repos = append(repos, jsonRepo{Path: r.path, Commits: r.count})
	}

	return repos
}

func newJSONWeekdays(bars []bar) []jsonWeekday {
	weekdays := make([]jsonWeekday, 0, len(bars))
	for i, b := range bars {
		weekdays = append(weekdays, jsonWeekday{Weekday: time.Weekday(i).String(), Commits: b.count})
	}

	return weekdays
}

func newJSONHours(hourly [24]int) []jsonHour {
	hours := make([]jsonHour, 0, len(hourly))
	for hour, count := range hourly {
		hours = append(hours, jsonHour{Hour: hour, Commits: count})
	}

	return hours
}

func printJSON(out io.Writer, r report) error {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(r)
}
