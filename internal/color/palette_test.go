package color

import (
	"fmt"
	"testing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
)

func TestDefaultPalette(t *testing.T) {
	p, err := NewPalette(nil, "")
	assert.NoError(t, err)

	const (
		none   = "\033[0;37;30m"
		low    = "\033[1;30;47m"
		medium = "\033[1;30;43m"
		high   = "\033[1;30;42m"
		today  = "\033[1;37;45m"
	)
	for val, want := range map[int]string{0: none, 1: low, 4: low, 5: medium, 9: medium, 10: high, 100: high} {
		assert.Equal(t, p.Escape(val, false), want, "val %d", val)
		assert.Equal(t, p.Escape(val, true), today, "today, val %d", val)
	}
}

func TestCustomLevels(t *testing.T) {
	t.Run("one level", func(t *testing.T) {
		p, err := NewPalette([]Level{{1, "cyan"}}, "red")
		assert.NoError(t, err)
		assert.Equal(t, p.Escape(0, false), emptyCell)
		assert.Equal(t, p.Escape(1, false), "\033[1;30;46m")
		assert.Equal(t, p.Escape(500, false), "\033[1;30;46m")
		assert.Equal(t, p.Escape(1, true), "\033[1;37;41m")
	})

	t.Run("five levels", func(t *testing.T) {
		p, err := NewPalette([]Level{{1, "16"}, {2, "17"}, {4, "18"}, {8, "19"}, {16, "20"}}, "")
		assert.NoError(t, err)
		for val, want := range map[int]int{1: 16, 2: 17, 3: 17, 4: 18, 7: 18, 8: 19, 15: 19, 16: 20, 99: 20} {
			assert.Equal(t, p.Escape(val, false), fmt.Sprintf("\033[1;37;48;5;%dm", want), "val %d", val)
		}
	})
}

func TestParseColorEscape(t *testing.T) {
	for name, want := range map[string]string{
		"black":    "\033[1;37;40m",
		"red":      "\033[1;37;41m",
		"green":    "\033[1;30;42m",
		"yellow":   "\033[1;30;43m",
		"blue":     "\033[1;37;44m",
		"magenta":  "\033[1;37;45m",
		"cyan":     "\033[1;30;46m",
		"white":    "\033[1;30;47m",
		" GREEN\t": "\033[1;30;42m",
		"2":        "\033[1;30;48;5;2m",
		"8":        "\033[1;37;48;5;8m",
		"12":       "\033[1;37;48;5;12m",
		"15":       "\033[1;30;48;5;15m",
		"22":       "\033[1;37;48;5;22m",
		"28":       "\033[1;37;48;5;28m",
		"34":       "\033[1;30;48;5;34m",
		"40":       "\033[1;30;48;5;40m",
		"232":      "\033[1;37;48;5;232m",
		"255":      "\033[1;30;48;5;255m",
	} {
		got, _, err := parseColor(name)
		assert.NoError(t, err, "%q", name)
		assert.Equal(t, got, want, "%q", name)
	}
}

func TestNewPaletteErrors(t *testing.T) {
	for _, c := range []struct {
		name   string
		levels []Level
		today  string
		want   string
	}{
		{"no levels", []Level{}, "", "at least one level"},
		{"first is 0", []Level{{0, "red"}}, "", "must be from 1, not 0"},
		{"first is 2", []Level{{2, "red"}}, "", "must be from 1, not 2"},
		{"repeated", []Level{{1, "red"}, {1, "blue"}}, "", "1 comes after 1"},
		{"decreasing", []Level{{1, "red"}, {9, "blue"}, {5, "green"}}, "", "5 comes after 9"},
		{"unknown name", []Level{{1, "purple"}}, "", `heatmap level from 1: unknown color "purple"`},
		{"empty color", []Level{{1, ""}}, "", `unknown color ""`},
		{"too large", []Level{{1, "256"}}, "", `unknown color "256"`},
		{"negative", []Level{{1, "-1"}}, "", `unknown color "-1"`},
		{"bad today", nil, "pink", `heatmap today: unknown color "pink"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := NewPalette(c.levels, c.today)
			assert.Error(t, err)
			assert.Contains(t, err.Error(), c.want)
		})
	}
}

func TestHexColor(t *testing.T) {
	for name, want := range map[string]string{
		"black":   "#000000",
		"red":     "#c23621",
		"green":   "#25bc24",
		"yellow":  "#adad27",
		"blue":    "#492ee1",
		"magenta": "#d338d3",
		"cyan":    "#33bbc8",
		" White ": "#cbcccd",
		"0":       "#000000",
		"7":       "#cbcccd",
		"8":       "#818383",
		"15":      "#e9ebeb",
		"16":      "#000000",
		"22":      "#005f00",
		"208":     "#ff8700",
		"231":     "#ffffff",
		"232":     "#080808",
		"255":     "#eeeeee",
	} {
		_, n, err := parseColor(name)
		assert.NoError(t, err, "%q", name)
		assert.Equal(t, hexColor(n), want, "%q", name)
	}
}

func TestPaletteHex(t *testing.T) {
	p, err := NewPalette(nil, "")
	assert.NoError(t, err)
	for val, want := range map[int]string{0: "", 1: "#cbcccd", 4: "#cbcccd", 5: "#adad27", 9: "#adad27", 10: "#25bc24", 100: "#25bc24"} {
		assert.Equal(t, p.Hex(val), want, "val %d", val)
	}

	p, err = NewPalette([]Level{{1, "22"}, {3, "red"}}, "")
	assert.NoError(t, err)
	for val, want := range map[int]string{0: "", 1: "#005f00", 2: "#005f00", 3: "#c23621"} {
		assert.Equal(t, p.Hex(val), want, "custom, val %d", val)
	}
}
