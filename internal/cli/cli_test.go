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

func TestParseOptionsValidatesBack(t *testing.T) {
	for _, args := range [][]string{{"-back", "-1"}, {"-back", "21"}} {
		errOut := &bytes.Buffer{}

		_, err := ParseOptions(args, errOut)

		assert.Error(t, err, "%v", args)
		assert.Equal(t, errOut.String(), "invalid -back value: must be between 0 and 20 (inclusive)\n")
	}
}

func TestOptionsValidateBackBoundaries(t *testing.T) {
	for _, back := range []int{-1, 21} {
		err := (Options{Back: back}).Validate()
		assert.Error(t, err, "back %d", back)
		if err != nil {
			assert.Equal(t, err.Error(), "invalid -back value: must be between 0 and 20 (inclusive)")
		}
	}

	for _, back := range []int{0, 20} {
		err := (Options{Back: back}).Validate()
		assert.NoError(t, err, "back %d", back)
	}
}

func TestParseOptionsBack(t *testing.T) {
	opts, err := ParseOptions(nil, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.Equal(t, opts.Back, 0)

	opts, err = ParseOptions([]string{"-back", "2"}, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.Equal(t, opts.Back, 2)
}

func TestParseOptionsRemove(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	opts, err := ParseOptions([]string{"-remove", "~/git"}, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.Equal(t, opts.Remove, filepath.Join(home, "git"))

	opts, err = ParseOptions([]string{"-remove-recursive", "~/git"}, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.Equal(t, opts.RemoveRecursive, filepath.Join(home, "git"))
}

func TestParseOptionsRejectsMultipleActions(t *testing.T) {
	for _, args := range [][]string{
		{"-add", "a", "-remove", "b"},
		{"-add", "a", "-remove-recursive", "b"},
		{"-remove", "a", "-remove-recursive", "b"},
	} {
		errOut := &bytes.Buffer{}

		_, err := ParseOptions(args, errOut)

		assert.Error(t, err, "%v", args)
		assert.Equal(t, errOut.String(), "use only one of -add, -remove and -remove-recursive\n")
	}
}
