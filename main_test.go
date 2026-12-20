package main

import (
	"bytes"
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
