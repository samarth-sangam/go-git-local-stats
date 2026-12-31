package stat

import (
	"bytes"
	"fmt"
	"io"

	"github.com/samarth-sangam/go-git-local-stats/internal/color"
)

const (
	svgCell     = 10
	svgStep     = 14
	svgLeft     = 32
	svgTop      = 20
	svgRight    = 14
	svgBottom   = 28
	svgHeight   = svgTop + 7*svgStep + svgBottom
	svgMinWidth = 340

	// These grays are readable on both white and near-black pages. An image in a
	// README cannot tell which of the two it is shown on.
	svgText  = "#797979"
	svgEmpty = "#808080"
)

func printSVG(out io.Writer, commits map[int]int, s summary, w window, palette *color.Palette) error {
	width := max(svgMinWidth, svgLeft+w.columns()*svgStep+svgRight)
	total := fmt.Sprintf("%s from %s to %s", plural(s.total, "commit"), dateDaysAgo(w.end, w.oldestDay()), dateDaysAgo(w.end, 0))

	b := &bytes.Buffer{}
	fmt.Fprintf(b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img" aria-label="%s">`+"\n",
		width, svgHeight, width, svgHeight, total)

	fmt.Fprintf(b, `<g fill="%s" font-family="-apple-system, 'Segoe UI', Helvetica, Arial, sans-serif" font-size="10">`+"\n", svgText)
	for week, label := range monthLabels(w) {
		if label != "" {
			fmt.Fprintf(b, `<text x="%d" y="%d">%s</text>`+"\n", svgLeft+week*svgStep, svgTop-7, label)
		}
	}
	for _, day := range []struct {
		row  int
		name string
	}{{1, "Mon"}, {3, "Wed"}, {5, "Fri"}} {
		fmt.Fprintf(b, `<text x="%d" y="%d" text-anchor="end">%s</text>`+"\n", svgLeft-7, svgTop+day.row*svgStep+9, day.name)
	}
	fmt.Fprintf(b, `<text x="%d" y="%d" font-size="12">%s</text>`+"\n</g>\n", svgLeft, svgHeight-10, total)
	fmt.Fprintf(b, `<g transform="translate(%d.5 %d.5)" stroke="%s" stroke-opacity="0.35">`+"\n", svgLeft, svgTop, svgEmpty)
	cols := buildCols(commits)
	offset := calcOffset(w.end)
	last := w.columns() - 1
	for daysAgo := w.oldestDay(); daysAgo >= 0; daysAgo-- {
		week, day := (daysAgo+offset)/7, (daysAgo+offset)%7
		count := cols[week][day]

		fill := fmt.Sprintf(`fill="%s"`, palette.Hex(count))
		if count == 0 {
			fill = fmt.Sprintf(`fill="%s" fill-opacity="0.12"`, svgEmpty)
		}
		fmt.Fprintf(b, `<rect x="%d" y="%d" width="%d" height="%d" rx="2" %s><title>%s: %s</title></rect>`+"\n",
			(last-week)*svgStep, (numberOfDaysInAWeekZeroIndexed-day)*svgStep, svgCell, svgCell, fill,
			dateDaysAgo(w.end, daysAgo), plural(count, "commit"))
	}
	fmt.Fprint(b, "</g>\n</svg>\n")

	_, err := out.Write(b.Bytes())
	return err
}
