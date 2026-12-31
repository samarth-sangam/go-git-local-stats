package stat

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
	"github.com/samarth-sangam/go-git-local-stats/internal/color"
)

const svgTarget = "me@example.com"

type svgRect struct {
	X      int    `xml:"x,attr"`
	Y      int    `xml:"y,attr"`
	Width  int    `xml:"width,attr"`
	Height int    `xml:"height,attr"`
	Fill   string `xml:"fill,attr"`
	Title  string `xml:"title"`
}

type svgLabel struct {
	X    int    `xml:"x,attr"`
	Text string `xml:",chardata"`
}

type svgImage struct {
	Width  int `xml:"width,attr"`
	Height int `xml:"height,attr"`
	Groups []struct {
		Texts []svgLabel `xml:"text"`
		Rects []svgRect  `xml:"rect"`
	} `xml:"g"`
}

func (s svgImage) cells() []svgRect {
	var cells []svgRect
	for _, g := range s.Groups {
		cells = append(cells, g.Rects...)
	}
	return cells
}

func (s svgImage) labels() []string {
	var labels []string
	for _, g := range s.Groups {
		for _, text := range g.Texts {
			labels = append(labels, text.Text)
		}
	}
	return labels
}

func statsSVG(t *testing.T, repos []string, now time.Time, opts Options) (string, svgImage) {
	t.Helper()
	opts.SVG = true
	if opts.Palette == nil {
		opts.Palette = defaultPalette(t)
	}
	out := &bytes.Buffer{}
	assert.NoError(t, Stats([]string{svgTarget}, repos, now, opts, out), "Stats")

	// Unmarshal stops at the end of the root element, so read all of it first.
	decoder := xml.NewDecoder(bytes.NewReader(out.Bytes()))
	for {
		_, err := decoder.Token()
		if err == io.EOF {
			break
		}
		assert.NoError(t, err, "valid XML")
	}

	var image svgImage
	assert.NoError(t, xml.Unmarshal(out.Bytes(), &image), "Unmarshal")
	return out.String(), image
}

func TestSVGCells(t *testing.T) {
	// The clocks change at midnight in Havana, so 2026-03-08 has no 00:30.
	havana := time.Date(2026, 12, 26, 0, 30, 0, 0, mustLoadLocation(t, "America/Havana"))
	ends := []time.Time{havana}
	for i := range 7 {
		ends = append(ends, fixedNow.AddDate(0, 0, i))
	}

	for _, now := range ends {
		for _, days := range []int{1, 2, 7, 8, 30, DefaultDays, MaxDays} {
			_, image := statsSVG(t, nil, now, Options{Days: days})
			cells := image.cells()
			assert.RequireEqual(t, len(cells), days, "%s, %d days", now, days)

			for i, cell := range cells {
				day, err := time.Parse(time.DateOnly, dateDaysAgo(now, days-1-i))
				assert.NoError(t, err)
				assert.RequireEqual(t, cell.Title, day.Format(time.DateOnly)+": 0 commits")
				assert.RequireEqual(t, cell.Y, int(day.Weekday())*svgStep, "row of %s", cell.Title)
				assert.True(t, svgLeft+cell.X+cell.Width < image.Width, "%s is cut off", cell.Title)

				if i == 0 {
					assert.RequireEqual(t, cell.X, 0, "%d days start at the left", days)
					continue
				}
				wantX := cells[i-1].X
				if day.Weekday() == time.Sunday {
					wantX += svgStep
				}
				assert.RequireEqual(t, cell.X, wantX, "column of %s", cell.Title)
			}
		}
	}
}

func TestSVGCounts(t *testing.T) {
	dir, repo := initRepo(t)
	for daysAgo, count := range map[int]int{0: 1, 2: 5, 3: 10, 183: 2, 184: 1} {
		for range count {
			commitAs(t, repo, svgTarget, fixedNow.AddDate(0, 0, -daysAgo))
		}
	}

	got, image := statsSVG(t, []string{dir}, fixedNow, Options{Days: DefaultDays})
	active := map[string]string{}
	for _, cell := range image.cells() {
		if cell.Fill != svgEmpty {
			active[cell.Title] = cell.Fill
		}
	}
	assert.MapEqual(t, active, map[string]string{
		"2026-12-20: 1 commit":   "#cbcccd", // today has no color of its own
		"2026-12-18: 5 commits":  "#adad27",
		"2026-12-17: 10 commits": "#25bc24",
		"2026-06-20: 2 commits":  "#cbcccd",
	})
	assert.SliceEqual(t, image.labels(), []string{
		"Jul", "Aug", "Sep", "Oct", "Nov", "Dec", "Mon", "Wed", "Fri",
		"18 commits from 2026-06-20 to 2026-12-20",
	})

	narrow, _ := statsSVG(t, []string{dir}, fixedNow, Options{Days: DefaultDays, Width: 40})
	assert.Equal(t, narrow, got, "the terminal width does not matter")
}

func TestSVGCustomPalette(t *testing.T) {
	dir, repo := initRepo(t)
	for daysAgo, count := range map[int]int{0: 1, 1: 3} {
		for range count {
			commitAs(t, repo, svgTarget, fixedNow.AddDate(0, 0, -daysAgo))
		}
	}
	palette, err := color.NewPalette([]color.Level{{From: 1, Color: "blue"}, {From: 3, Color: "34"}}, "red")
	assert.NoError(t, err)

	_, image := statsSVG(t, []string{dir}, fixedNow, Options{Days: 3, Palette: palette})
	var fills []string
	for _, cell := range image.cells() {
		fills = append(fills, cell.Fill)
	}
	assert.SliceEqual(t, fills, []string{svgEmpty, "#00af00", "#492ee1"})
}

func TestSVGOlderPage(t *testing.T) {
	_, image := statsSVG(t, nil, fixedNow, Options{Back: 1, Days: DefaultDays})
	labels := image.labels()
	assert.Equal(t, labels[len(labels)-1], "0 commits from 2025-12-20 to 2026-06-21")
}

func TestSVGIsSafeToPublish(t *testing.T) {
	dir, repo := initRepo(t)
	commitAs(t, repo, svgTarget, fixedNow)

	got, _ := statsSVG(t, []string{dir}, fixedNow, Options{Days: DefaultDays})
	for _, unwanted := range []string{"@", dir, "tester", "<script", "<style", "href", "url("} {
		assert.True(t, !strings.Contains(got, unwanted), "the image contains %q", unwanted)
	}
	assert.Equal(t, strings.Count(got, "http"), 1, "only the SVG namespace")
}

func TestSVGReportsWriteError(t *testing.T) {
	want := errors.New("disk full")
	opts := Options{Days: 1, SVG: true, Palette: defaultPalette(t)}
	assert.ErrorIs(t, Stats(nil, nil, fixedNow, opts, failingWriter{want}), want)
}
