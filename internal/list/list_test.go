package list

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/go-git/go-git/v6"
	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
	"github.com/samarth-sangam/go-git-local-stats/internal/config"
)

func initRepo(t *testing.T, path string) {
	t.Helper()
	repo, err := git.PlainInit(path, false)
	assert.NoError(t, err)
	assert.NoError(t, repo.Close())
}

func TestPrintRepositories(t *testing.T) {
	root := t.TempDir()
	ok := filepath.Join(root, "z-ok")
	missing := filepath.Join(root, "missing")
	plain := filepath.Join(root, "plain")
	initRepo(t, ok)
	assert.NoError(t, os.Mkdir(plain, 0755))

	out := &bytes.Buffer{}
	Print(config.Config{Repositories: []string{ok, missing, plain}}, "", out)

	assert.Equal(t, out.String(), "Repositories (3):\n\n"+
		ok+"\n"+
		missing+" (missing)\n"+
		plain+" (not a Git repository)\n"+
		"\nNo emails; save one with -add-email\n")
}

func TestPrintUnreadableRepository(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("folder permissions are not enforced here")
	}
	path := filepath.Join(t.TempDir(), "locked")
	initRepo(t, path)
	assert.NoError(t, os.Chmod(path, 0))
	t.Cleanup(func() { _ = os.Chmod(path, 0755) })

	out := &bytes.Buffer{}
	Print(config.Config{Repositories: []string{path}}, "", out)

	assert.Contains(t, out.String(), path+" (cannot be opened: ")
}

func TestPrintEmails(t *testing.T) {
	for _, c := range []struct {
		name   string
		global string
		saved  []string
		want   string
	}{
		{"none", "", nil, "No emails; save one with -add-email\n"},
		{"global only", "Me@X.com", nil, "Emails (1):\n\nMe@X.com (global)\n"},
		{"saved only", "", []string{"b@x.com", "a@x.com"}, "Emails (2):\n\nb@x.com\na@x.com\n"},
		{"global first", "Me@X.com", []string{"a@x.com"}, "Emails (2):\n\nMe@X.com (global)\na@x.com\n"},
		{"global also saved", "Me@X.com", []string{"a@x.com", "me@x.com"}, "Emails (2):\n\nMe@X.com (global)\na@x.com\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := &bytes.Buffer{}
			Print(config.Config{Emails: c.saved}, c.global, out)
			assert.Equal(t, out.String(), "No saved repositories; add some with -add\n\n"+c.want)
		})
	}
}
