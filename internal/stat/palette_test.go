package stat

import (
	"bytes"
	"testing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
	"github.com/samarth-sangam/go-git-local-stats/internal/color"
)

func defaultPalette(t *testing.T) *color.Palette {
	t.Helper()
	palette, err := color.NewPalette(nil, "")
	assert.NoError(t, err)
	return palette
}

func TestStatsCustomPalette(t *testing.T) {
	const target = "me@example.com"
	dir, repo := initRepo(t)
	for daysAgo, count := range map[int]int{0: 1, 2: 2, 3: 3} {
		for range count {
			commitAs(t, repo, target, fixedNow.AddDate(0, 0, -daysAgo))
		}
	}

	palette, err := color.NewPalette([]color.Level{{From: 1, Color: "blue"}, {From: 3, Color: "34"}}, "red")
	assert.NoError(t, err)

	out := &bytes.Buffer{}
	opts := Options{Days: DefaultDays, Palette: palette}
	assert.NoError(t, Stats([]string{target}, []string{dir}, fixedNow, opts, out))

	assert.Contains(t, out.String(), "\033[1;37;41m  1 ", "today")
	assert.Contains(t, out.String(), "\033[1;37;44m  2 ", "first level")
	assert.Contains(t, out.String(), "\033[1;30;48;5;34m  3 ", "second level")
}
