package color

import (
	"bytes"
	"testing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
)

func TestDecide(t *testing.T) {
	for _, c := range []struct {
		name, mode, noColor, term string
		terminal, want            bool
	}{
		{"auto on a terminal", Auto, "", "xterm-256color", true, true},
		{"auto without TERM", Auto, "", "", true, true}, // normal on Windows
		{"auto when piped", Auto, "", "xterm-256color", false, false},
		{"auto with NO_COLOR", Auto, "1", "xterm-256color", true, false},
		{"auto with NO_COLOR=0", Auto, "0", "xterm-256color", true, false},
		{"auto on a dumb terminal", Auto, "", "dumb", true, false},
		{"always beats everything", Always, "1", "dumb", false, true},
		{"never on a terminal", Never, "", "xterm-256color", true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, decide(c.mode, c.noColor, c.term, c.terminal), c.want)
		})
	}
}

func TestEnabledWithoutTerminal(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")

	assert.Equal(t, Enabled(Auto, &bytes.Buffer{}), false)
	assert.Equal(t, Enabled(Always, &bytes.Buffer{}), true)
}
