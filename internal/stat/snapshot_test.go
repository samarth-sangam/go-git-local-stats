package stat

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
)

var update = flag.Bool("update", false, "rewrite the snapshot files in testdata")

func assertSnapshot(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name+".snapshot")
	if *update {
		assert.NoError(t, os.MkdirAll("testdata", 0o755), "MkdirAll")
		assert.NoError(t, os.WriteFile(path, got, 0o644), "WriteFile")
		return
	}

	want, err := os.ReadFile(path)
	assert.NoError(t, err, "ReadFile")
	if !bytes.Equal(got, want) {
		t.Errorf("output differs from %s\ngot:\n%s\nwant:\n%s", path, got, want)
	}
}

func TestStatsSnapshot(t *testing.T) {
	const target = "me@example.com"
	saturday := fixedNow.AddDate(0, 0, -1)

	// Days before the window's end, oldest first. 183 is the oldest day shown,
	// so 184 must not appear.
	commits := []struct{ daysAgo, count int }{
		{184, 3},
		{183, 2},
		{100, 12},
		{40, 5},
		{1, 4},
		{0, 1},
	}

	for _, c := range []struct {
		name string
		now  time.Time
		back int
	}{
		{"sunday", fixedNow, 0},
		{"saturday", saturday, 0},
		{"sunday_back_1", fixedNow, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, repo := initRepo(t)
			end := newWindow(c.now, c.back, DefaultDays).end
			for _, day := range commits {
				for range day.count {
					commitAs(t, repo, target, end.AddDate(0, 0, -day.daysAgo))
				}
			}

			out := &bytes.Buffer{}
			opts := Options{Back: c.back, Days: DefaultDays, AllBranches: false, Palette: defaultPalette(t)}
			Stats([]string{target}, []string{dir}, c.now, opts, out)
			assertSnapshot(t, c.name, out.Bytes())
		})
	}
}
