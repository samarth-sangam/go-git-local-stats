package emails

import (
	"bytes"
	"io"
	"os"
	"runtime"
	"testing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
	"github.com/samarth-sangam/go-git-local-stats/internal/config"
)

// setup points HOME at a temp dir and, if cfg is given, writes it as the
// saved config. It returns the config file's path.
func setup(t *testing.T, cfg *config.Config) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	file, err := config.GetDefaultFile()
	assert.NoError(t, err)
	if cfg != nil {
		assert.NoError(t, config.Save(file, *cfg))
	}
	return file
}

func readFile(t *testing.T, file string) string {
	t.Helper()
	raw, err := os.ReadFile(file)
	assert.NoError(t, err)
	return string(raw)
}

func TestAddEmail(t *testing.T) {
	t.Run("adds trimmed and lowercased", func(t *testing.T) {
		setup(t, nil)
		out := &bytes.Buffer{}

		assert.NoError(t, AddEmail("  John.Doe@Example.com ", out))
		assert.Equal(t, out.String(), "Added email: john.doe@example.com\n")

		got, err := GetConfiguredEmails()
		assert.NoError(t, err)
		assert.SliceEqual(t, got, []string{"john.doe@example.com"})
	})

	t.Run("duplicate in another case is reported, file untouched", func(t *testing.T) {
		file := setup(t, &config.Config{Emails: []string{"a@x.com", "me@x.com"}})
		before := readFile(t, file)
		out := &bytes.Buffer{}

		assert.NoError(t, AddEmail("ME@X.com", out))
		assert.Equal(t, out.String(), "Email already saved: me@x.com\n")
		assert.Equal(t, readFile(t, file), before, "file unchanged")
	})

	t.Run("invalid is rejected, nothing printed or saved", func(t *testing.T) {
		file := setup(t, &config.Config{Emails: []string{"a@x.com"}})
		before := readFile(t, file)
		out := &bytes.Buffer{}

		err := AddEmail("not-an-email", out)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "is not an email address")
		assert.Equal(t, out.String(), "")
		assert.Equal(t, readFile(t, file), before, "file unchanged")
	})

	t.Run("keeps repositories and exclude", func(t *testing.T) {
		file := setup(t, &config.Config{
			Repositories: []string{"/git/a"},
			Exclude:      []string{"build"},
		})

		assert.NoError(t, AddEmail("me@x.com", io.Discard))

		got, err := config.Load(file)
		assert.NoError(t, err)
		assert.SliceEqual(t, got.Repositories, []string{"/git/a"})
		assert.SliceEqual(t, got.Exclude, []string{"build"})
		assert.SliceEqual(t, got.Emails, []string{"me@x.com"})
	})

	t.Run("save failure is returned, nothing printed", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("read-only files are still writable here")
		}
		file := setup(t, &config.Config{})
		assert.NoError(t, os.Chmod(file, 0400))
		out := &bytes.Buffer{}

		assert.ErrorIs(t, AddEmail("me@x.com", out), config.FileCannotBeWritten)
		assert.Equal(t, out.String(), "")
	})
}

func TestRemoveEmail(t *testing.T) {
	t.Run("removes a match in another case and saves", func(t *testing.T) {
		setup(t, &config.Config{Emails: []string{"a@x.com", "b@x.com"}})
		out := &bytes.Buffer{}

		assert.NoError(t, RemoveEmail(" A@X.COM ", out))
		assert.Equal(t, out.String(), "Removed email: a@x.com\n")

		got, err := GetConfiguredEmails()
		assert.NoError(t, err)
		assert.SliceEqual(t, got, []string{"b@x.com"}, "removal is saved")
	})

	t.Run("unknown email is an error, file untouched", func(t *testing.T) {
		file := setup(t, &config.Config{Emails: []string{"a@x.com"}})
		before := readFile(t, file)
		out := &bytes.Buffer{}

		err := RemoveEmail("z@x.com", out)
		assert.ErrorIs(t, err, NoSavedEmailMatches)
		assert.Contains(t, err.Error(), "No saved email matches (z@x.com)")
		assert.Equal(t, out.String(), "")
		assert.Equal(t, readFile(t, file), before, "file unchanged")
	})

	t.Run("keeps repositories and exclude", func(t *testing.T) {
		file := setup(t, &config.Config{
			Repositories: []string{"/git/a"},
			Exclude:      []string{"build"},
			Emails:       []string{"me@x.com"},
		})

		assert.NoError(t, RemoveEmail("me@x.com", io.Discard))

		got, err := config.Load(file)
		assert.NoError(t, err)
		assert.SliceEqual(t, got.Repositories, []string{"/git/a"})
		assert.SliceEqual(t, got.Exclude, []string{"build"})
		assert.SliceEqual(t, got.Emails, []string{})
		assert.Contains(t, readFile(t, file), `"emails": []`)
	})

	t.Run("same spelling twice is saved once", func(t *testing.T) {
		setup(t, nil)
		assert.NoError(t, AddEmail("me@x.com", io.Discard))
		out := &bytes.Buffer{}
		assert.NoError(t, AddEmail("me@x.com", out))
		assert.Equal(t, out.String(), "Email already saved: me@x.com\n")

		got, err := GetConfiguredEmails()
		assert.NoError(t, err)
		assert.SliceEqual(t, got, []string{"me@x.com"})
	})
}

func TestGetConfiguredEmails(t *testing.T) {
	t.Run("no config file yet", func(t *testing.T) {
		setup(t, nil)
		got, err := GetConfiguredEmails()
		assert.NoError(t, err)
		assert.True(t, got != nil, "never nil")
		assert.SliceEqual(t, got, []string{})
	})

	t.Run("returns saved emails in order", func(t *testing.T) {
		setup(t, &config.Config{Emails: []string{"b@x.com", "a@x.com"}})
		got, err := GetConfiguredEmails()
		assert.NoError(t, err)
		assert.SliceEqual(t, got, []string{"b@x.com", "a@x.com"})
	})
}

func TestStopsOnInvalidConfig(t *testing.T) {
	const invalid = `{"emails": [`
	actions := map[string]func(io.Writer) error{
		"add":    func(out io.Writer) error { return AddEmail("me@x.com", out) },
		"remove": func(out io.Writer) error { return RemoveEmail("me@x.com", out) },
		"get": func(io.Writer) error {
			_, err := GetConfiguredEmails()
			return err
		},
	}

	for name, action := range actions {
		t.Run(name, func(t *testing.T) {
			file := setup(t, nil)
			assert.NoError(t, os.WriteFile(file, []byte(invalid), 0600))
			out := &bytes.Buffer{}

			assert.ErrorIs(t, action(out), config.FileIsInvalid)
			assert.Equal(t, out.String(), "", "nothing printed")
			assert.Equal(t, readFile(t, file), invalid, "file unchanged")
		})
	}

	t.Run("no config file yet is no match", func(t *testing.T) {
		setup(t, nil)
		err := RemoveEmail("me@x.com", io.Discard)
		assert.ErrorIs(t, err, NoSavedEmailMatches)
	})
}
