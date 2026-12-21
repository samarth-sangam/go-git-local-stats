package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
)

func TestRunVersion(t *testing.T) {
	out := &bytes.Buffer{}
	errOut := &bytes.Buffer{}
	version = "1.2.3"
	t.Cleanup(func() { version = "dev" })
	code := run([]string{"-version"}, out, errOut)

	assert.Equal(t, code, 0)
	assert.Contains(t, out.String(), "go-git-local-stats 1.2.3")
	assert.Equal(t, errOut.String(), "")
}

func TestRunReportsUnexpectedArguments(t *testing.T) {
	out := &bytes.Buffer{}
	errOut := &bytes.Buffer{}

	code := run([]string{"-add", "a", "b"}, out, errOut)

	assert.Equal(t, code, 1)
	assert.Contains(t, errOut.String(), "unexpected argument(s): b")
}

func TestRunRemove(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	saved := filepath.Join(home, ".go-git-local-stats")
	assert.NoError(t, os.WriteFile(saved, []byte("/git/work/api\n/git/other"), 0600))

	out := &bytes.Buffer{}
	errOut := &bytes.Buffer{}

	code := run([]string{"-remove", "/git/work"}, out, errOut)
	assert.Equal(t, code, 1)
	assert.Contains(t, errOut.String(), "No saved repository matches (/git/work): 1 saved beneath it, use -remove-recursive to remove\n")

	code = run([]string{"-remove-recursive", "/git/work"}, out, errOut)
	assert.Equal(t, code, 0)
	assert.Contains(t, out.String(), "/git/work/api")

	code = run([]string{"-remove", "/git/other"}, out, errOut)
	assert.Equal(t, code, 0)
}
