package stat

import (
	"bytes"
	"regexp"
	"testing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
	"github.com/samarth-sangam/go-git-local-stats/internal/color"
)

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func TestPlainOutputIsColoredOutputWithoutEscapes(t *testing.T) {
	const target = "me@example.com"
	dir, repo := initRepo(t)
	for daysAgo, count := range map[int]int{0: 1, 3: 5, 40: 12} {
		for range count {
			commitAs(t, repo, target, fixedNow.AddDate(0, 0, -daysAgo))
		}
	}

	render := func(palette *color.Palette) string {
		out := &bytes.Buffer{}
		opts := Options{Days: DefaultDays, Palette: palette}
		assert.NoError(t, Stats([]string{target}, []string{dir}, fixedNow, opts, out))
		return out.String()
	}

	colored, plain := render(defaultPalette(t)), render(nil)
	assert.True(t, ansi.MatchString(colored), "colored output has no escapes")
	assert.Equal(t, plain, ansi.ReplaceAllString(colored, ""))
}

func TestPrintCellPlain(t *testing.T) {
	for val, want := range map[int]string{0: "  - ", 7: "  7 ", 10: " 10 ", 100: "100 "} {
		for _, today := range []bool{false, true} {
			out := &bytes.Buffer{}
			printCell(out, val, today, nil)
			assert.Equal(t, out.String(), want, "val %d, today %t", val, today)
		}
	}
}
