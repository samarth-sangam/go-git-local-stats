package color

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	defaultToday = "magenta"
	emptyCell    = "\033[0;37;30m"

	darkText  = 30
	lightText = 37

	darkTextBrightness = 90
)

var ansiNames = []string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"}

type Level struct {
	From  int    `json:"from"`
	Color string `json:"color"`
}

type paletteLevel struct {
	from   int
	escape string
}

type Palette struct {
	levels []paletteLevel
	today  string
}

func defaultLevels() []Level {
	return []Level{{From: 1, Color: "white"}, {From: 5, Color: "yellow"}, {From: 10, Color: "green"}}
}

func NewPalette(levels []Level, today string) (*Palette, error) {
	if levels == nil {
		levels = defaultLevels()
	}
	if today == "" {
		today = defaultToday
	}

	if len(levels) == 0 {
		return nil, errors.New("heatmap levels must have at least one level")
	}
	if levels[0].From != 1 {
		return nil, fmt.Errorf("the first heatmap level must be from 1, not %d", levels[0].From)
	}

	p := &Palette{levels: make([]paletteLevel, 0, len(levels))}
	for i, level := range levels {
		if i > 0 && level.From <= levels[i-1].From {
			return nil, fmt.Errorf("heatmap levels must be in increasing order: %d comes after %d", level.From, levels[i-1].From)
		}

		escape, err := cellEscape(level.Color)
		if err != nil {
			return nil, fmt.Errorf("heatmap level from %d: %w", level.From, err)
		}
		p.levels = append(p.levels, paletteLevel{from: level.From, escape: escape})
	}

	escape, err := cellEscape(today)
	if err != nil {
		return nil, fmt.Errorf("heatmap today: %w", err)
	}
	p.today = escape

	return p, nil
}

func (p *Palette) Escape(val int, today bool) string {
	if today {
		return p.today
	}
	for i := len(p.levels) - 1; i >= 0; i-- {
		if val >= p.levels[i].from {
			return p.levels[i].escape
		}
	}
	return emptyCell
}

func cellEscape(name string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(name))
	for i, ansiName := range ansiNames {
		if normalized == ansiName {
			return fmt.Sprintf("\033[1;%d;%dm", textFor(i), 40+i), nil
		}
	}

	n, err := strconv.ParseUint(normalized, 10, 8)
	if err != nil {
		return "", fmt.Errorf("unknown color %q: use %s or a number from 0 to 255", name, strings.Join(ansiNames, ", "))
	}
	return fmt.Sprintf("\033[1;%d;48;5;%dm", textFor(int(n)), n), nil
}

func textFor(n int) int {
	switch n {
	case 0, 1, 4, 5, 8, 12:
		return lightText
	}
	if n < 16 || brightness(n) >= darkTextBrightness {
		return darkText
	}
	return lightText
}

func brightness(n int) int {
	if n >= 232 {
		return 8 + 10*(n-232)
	}

	steps := [...]int{0, 95, 135, 175, 215, 255}
	n -= 16
	r, g, b := steps[n/36], steps[n/6%6], steps[n%6]
	return (299*r + 587*g + 114*b) / 1000
}
