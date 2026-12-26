package stat

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
)

func TestWindowFit(t *testing.T) {
	for weekday := range 7 {
		now := fixedNow.AddDate(0, 0, weekday)
		for days := 1; days <= MaxDays; days++ {
			w := newWindow(now, 0, days)
			for width := range 231 {
				got := w.fit(width)
				if width == 0 || width >= w.width() {
					assert.RequireEqual(t, got, w, "%s, %d days, width %d", now.Weekday(), days, width)
					continue
				}

				assert.RequireEqual(t, got.columns(), max(1, (width-5)/4), "%s, %d days, width %d", now.Weekday(), days, width)
				assert.True(t, got.days <= w.days, "%d days became %d", w.days, got.days)
				assert.RequireEqual(t, got.end, w.end)
				assert.RequireEqual(t, got.current, w.current)
			}
		}
	}
}

func TestStatsFitsWidth(t *testing.T) {
	const target = "me@example.com"
	const allWeeks = 28
	dir, repo := initRepo(t)
	for _, daysAgo := range []int{0, 3, 40, 183} {
		commitAs(t, repo, target, fixedNow.AddDate(0, 0, -daysAgo))
	}

	render := func(opts Options) string {
		out := &bytes.Buffer{}
		opts.Days = DefaultDays
		assert.NoError(t, Stats([]string{target}, []string{dir}, fixedNow, opts, out))
		return out.String()
	}

	_, wantSummary, _ := strings.Cut(render(Options{}), "\n\n")

	for _, c := range []struct{ width, weeks int }{
		{0, allWeeks},
		{200, allWeeks},
		{117, allWeeks},
		{116, 27},
		{80, 18},
		{40, 8},
		{9, 1},
		{1, 1},
	} {
		t.Run(fmt.Sprintf("width %d", c.width), func(t *testing.T) {
			heatmap, summary, _ := strings.Cut(render(Options{Width: c.width}), "\n\n")
			assert.Equal(t, summary, wantSummary)

			lines := strings.Split(heatmap, "\n")
			if c.weeks < allWeeks {
				assert.Equal(t, lines[0], fmt.Sprintf("Showing the latest %d of 28 weeks (all need 117 columns)", c.weeks))
				lines = lines[1:]
			}

			assert.RequireEqual(t, len(lines), 8, "lines (month header + 7 weekdays)")
			assert.True(t, len(lines[0]) <= 5+c.weeks*4, "month header %q is too long", lines[0])
			for _, row := range lines[1:] {
				assert.Equal(t, len(row), 5+c.weeks*4, "length of %q", row)
			}
			assert.True(t, strings.HasSuffix(lines[1], "  1 "), "today is missing from %q", lines[1])
		})
	}

	assert.Equal(t, render(Options{JSON: true, Width: 40}), render(Options{JSON: true}))
}
