package config

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
)

func writeFile(t *testing.T, content string) string {
	t.Helper()
	filePath := filepath.Join(t.TempDir(), "config")
	assert.NoError(t, os.WriteFile(filePath, []byte(content), 0600))
	return filePath
}

func readFile(t *testing.T, filePath string) string {
	t.Helper()
	raw, err := os.ReadFile(filePath)
	assert.NoError(t, err)
	return string(raw)
}

func TestSaveAndLoad(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "config")
	want := Config{Repositories: []string{"/a & b", "/c"}, Exclude: []string{"build"}}

	assert.NoError(t, Save(filePath, want))
	got, err := Load(filePath)
	assert.NoError(t, err)
	assert.SliceEqual(t, got.Repositories, want.Repositories)
	assert.SliceEqual(t, got.Exclude, want.Exclude)
	assert.Contains(t, readFile(t, filePath), `"/a & b"`, "& is not escaped")
}

func TestSaveWritesEmptyListsNotNull(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "config")
	assert.NoError(t, Save(filePath, Config{}))
	assert.Equal(t, readFile(t, filePath), "{\n  \"repositories\": [],\n  \"exclude\": []\n}\n")
}

func TestLoadCreatesDefaults(t *testing.T) {
	for name, content := range map[string]*string{
		"missing file":    nil,
		"empty file":      new(""),
		"whitespace only": new("  \n\t\n"),
	} {
		t.Run(name, func(t *testing.T) {
			filePath := filepath.Join(t.TempDir(), "config")
			if content != nil {
				filePath = writeFile(t, *content)
			}

			got, err := Load(filePath)
			assert.NoError(t, err)
			assert.Equal(t, len(got.Repositories), 0, "repositories")
			assert.True(t, got.Repositories != nil, "repositories should be non-nil")
			assert.SliceEqual(t, got.Exclude, DefaultExclude())

			info, err := os.Stat(filePath)
			assert.NoError(t, err)
			assert.Equal(t, info.Mode().Perm(), fs.FileMode(0600), "permissions")
			assert.True(t, strings.HasPrefix(readFile(t, filePath), "{"), "file should be JSON")
		})
	}
}

func TestLoadMigratesLineFormat(t *testing.T) {
	filePath := writeFile(t, "\n  /path/a  \r\n   \n/path/b\n/path/a\n")

	got, err := Load(filePath)
	assert.NoError(t, err)
	assert.SliceEqual(t, got.Repositories, []string{"/path/a", "/path/b"})
	assert.SliceEqual(t, got.Exclude, DefaultExclude())

	again, err := Load(filePath)
	assert.NoError(t, err)
	assert.SliceEqual(t, again.Repositories, got.Repositories, "reload after migration")
}

func TestLoadExclude(t *testing.T) {
	cases := []struct {
		name, content string
		want          []string
	}{
		{"missing key gives defaults", `{"repositories": []}`, DefaultExclude()},
		{"null gives defaults", `{"exclude": null}`, DefaultExclude()},
		{"empty list stays empty", `{"exclude": []}`, []string{}},
		{"entries are trimmed and deduplicated", `{"exclude": [" build ", "", "build", "dist"]}`, []string{"build", "dist"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Load(writeFile(t, c.content))
			assert.NoError(t, err)
			assert.SliceEqual(t, got.Exclude, c.want)
			assert.True(t, got.Exclude != nil, "exclude should be non-nil")
		})
	}
}

func TestLoadDoesNotRewriteValidJSON(t *testing.T) {
	content := `{"repositories":["/a"],   "exclude":["x"]}`
	filePath := writeFile(t, content)

	_, err := Load(filePath)
	assert.NoError(t, err)
	assert.Equal(t, readFile(t, filePath), content)
}

func TestLoadAcceptsBOM(t *testing.T) {
	got, err := Load(writeFile(t, "\xEF\xBB\xBF{\"repositories\": [\"/a\"]}"))
	assert.NoError(t, err)
	assert.SliceEqual(t, got.Repositories, []string{"/a"})
}

func TestLoadRejectsInvalidJSON(t *testing.T) {
	for name, content := range map[string]string{
		"unknown key":       `{"excludes": ["build"]}`,
		"missing brace":     "\n  \"repositories\": [\"/a\"]\n}",
		"trailing comma":    `{"repositories": ["/a"],}`,
		"trailing content":  `{"repositories": []} x`,
		"second object":     `{} {}`,
		"wrong type":        `{"exclude": "vendor"}`,
		"top-level list":    `["/a"]`,
		"exclude path":      `{"exclude": ["src/build"]}`,
		"exclude backslash": `{"exclude": ["src\\build"]}`,
		"exclude dot dot":   `{"exclude": [".."]}`,
	} {
		t.Run(name, func(t *testing.T) {
			filePath := writeFile(t, content)

			_, err := Load(filePath)
			assert.ErrorIs(t, err, FileIsInvalid)
			assert.Equal(t, readFile(t, filePath), content, "file unchanged")
		})
	}
}

func TestGetDefaultFile(t *testing.T) {
	t.Run("uses HOME", func(t *testing.T) {
		tempHome := t.TempDir()
		t.Setenv("HOME", tempHome)

		got, err := GetDefaultFile()
		assert.NoError(t, err)
		assert.Equal(t, got, filepath.Join(tempHome, defaultConfigFileName))
	})

	t.Run("HOME unset", func(t *testing.T) {
		t.Setenv("HOME", "")

		_, err := GetDefaultFile()
		assert.ErrorIs(t, err, DirCannotBeAccessed)
	})
}

func TestFileErrors(t *testing.T) {
	t.Run("Load without permission", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignores file permissions")
		}
		filePath := writeFile(t, "")
		assert.NoError(t, os.Chmod(filePath, 0))

		_, err := Load(filePath)
		assert.ErrorIs(t, err, FileCannotBeAccessed)
		assert.ErrorIs(t, err, fs.ErrPermission)
	})

	t.Run("Load a directory", func(t *testing.T) {
		_, err := Load(t.TempDir())
		assert.ErrorIs(t, err, FileCannotBeRead)
	})

	t.Run("Save in missing directory", func(t *testing.T) {
		err := Save(filepath.Join(t.TempDir(), "missing", "config"), Default())
		assert.ErrorIs(t, err, FileCannotBeWritten)
	})

	t.Run("Load creating a file in a missing directory", func(t *testing.T) {
		_, err := Load(filepath.Join(t.TempDir(), "missing", "config"))
		assert.ErrorIs(t, err, FileCannotBeWritten)
	})

	t.Run("Is compares kinds by value", func(t *testing.T) {
		err := error(&FileError{Kind: FileCannotBeRead, Path: "/p", Err: io.ErrUnexpectedEOF})

		assert.ErrorIs(t, err, NewFileErr("File cannot be read"), "equal kind")
		assert.NotErrorIs(t, err, FileCannotBeWritten, "different kind")
		assert.NotErrorIs(t, err, (*FileErr)(nil), "nil kind")
		assert.ErrorIs(t, err, io.ErrUnexpectedEOF, "Unwrap exposes the cause")
		assert.Equal(t, err.Error(), "File cannot be read (/p): unexpected EOF")
	})
}

func TestLoadNamesTheInvalidExcludeEntry(t *testing.T) {
	_, err := Load(writeFile(t, `{"exclude": ["build", " src/build "]}`))
	assert.ErrorIs(t, err, FileIsInvalid)
	assert.Contains(t, err.Error(), `exclude entry "src/build" must be a folder name, not a path`)
}
