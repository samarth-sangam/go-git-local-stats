package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
)

func TestParseOptions(t *testing.T) {
	opts, err := ParseOptions([]string{"-email", "  you@example.com  ", "-add", " /projects "}, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.Equal(t, opts.Email, "you@example.com")
	assert.Equal(t, opts.Folder, "/projects")
}

func TestExpandHomePath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	got, err := expandHomePath("~/git")
	assert.NoError(t, err)
	assert.Equal(t, got, filepath.Join(home, "git"))
}

func TestParseOptionsPrintsErrorsOnce(t *testing.T) {
	for _, args := range [][]string{{"-bogus"}, {"-add", "a", "b"}} {
		errOut := &bytes.Buffer{}

		_, err := ParseOptions(args, errOut)

		assert.Error(t, err, "%v", args)
		if err != nil {
			assert.Equal(t, strings.Count(errOut.String(), err.Error()), 1, "%v", args)
		}
	}
}
