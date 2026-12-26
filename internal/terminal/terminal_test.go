package terminal

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
)

func TestWidthWithoutTerminal(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	assert.NoError(t, err)
	defer f.Close()

	assert.Equal(t, Width(&bytes.Buffer{}), 0, "buffer")
	assert.Equal(t, Width(f), 0, "regular file")
}
