// Package testenv helps tests behave the same on Linux, macOS and Windows.
package testenv

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
)

// SetHome makes home the user's home folder and moves the user cache folder
// inside it, using the variables of every supported system.
func SetHome(t testing.TB, home string) {
	t.Helper()
	cache := filepath.Join(home, ".cache")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LocalAppData", cache)
}

// Abs makes a path like "/git/work" absolute on Windows too, where it has no
// drive letter. Elsewhere it returns the path unchanged.
func Abs(t testing.TB, path string) string {
	t.Helper()
	abs, err := filepath.Abs(path)
	assert.NoError(t, err)
	return abs
}

// LogText returns s as slog.TextHandler writes it inside a quoted message,
// where the backslashes of a Windows path are escaped.
func LogText(s string) string {
	quoted := strconv.Quote(s)
	return strings.TrimSuffix(strings.TrimPrefix(quoted, `"`), `"`)
}
