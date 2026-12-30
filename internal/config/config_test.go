package config

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
	"github.com/samarth-sangam/go-git-local-stats/internal/color"
	"github.com/samarth-sangam/go-git-local-stats/internal/testenv"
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
	want := Config{
		Repositories: []string{"/a & b", "/c"},
		Exclude:      []string{"build"},
		Emails:       []string{"me@example.com", "work@corp.com"},
	}

	assert.NoError(t, Save(filePath, want))
	got, err := Load(filePath)
	assert.NoError(t, err)
	assert.SliceEqual(t, got.Repositories, want.Repositories)
	assert.SliceEqual(t, got.Exclude, want.Exclude)
	assert.SliceEqual(t, got.Emails, want.Emails)
	assert.Contains(t, readFile(t, filePath), `"/a & b"`, "& is not escaped")
}

func TestSaveWritesEmptyListsNotNull(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "config")
	assert.NoError(t, Save(filePath, Config{}))
	assert.Equal(t, readFile(t, filePath), "{\n  \"repositories\": [],\n  \"exclude\": [],\n  \"emails\": []\n}\n")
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
			if runtime.GOOS != "windows" {
				assert.Equal(t, info.Mode().Perm(), fs.FileMode(0600), "permissions")
			}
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
		"heatmap no levels": `{"heatmap": {"levels": []}}`,
		"heatmap from 2":    `{"heatmap": {"levels": [{"from": 2, "color": "red"}]}}`,
		"heatmap color":     `{"heatmap": {"levels": [{"from": 1, "color": "purple"}]}}`,
		"heatmap number":    `{"heatmap": {"levels": [{"from": 1, "color": 22}]}}`,
		"heatmap today":     `{"heatmap": {"today": "256"}}`,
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
	t.Run("uses the home folder", func(t *testing.T) {
		tempHome := t.TempDir()
		testenv.SetHome(t, tempHome)

		got, err := GetDefaultFile()
		assert.NoError(t, err)
		assert.Equal(t, got, filepath.Join(tempHome, defaultConfigFileName))
	})

	t.Run("home folder unknown", func(t *testing.T) {
		testenv.SetHome(t, "")

		_, err := GetDefaultFile()
		assert.ErrorIs(t, err, DirCannotBeAccessed)
	})
}

func TestFileErrors(t *testing.T) {
	t.Run("Load without permission", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("file permissions are not enforced here")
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

func TestLoadNamesTheInvalidEmailEntry(t *testing.T) {
	_, err := Load(writeFile(t, `{"emails": ["me@x.com", " Not-An-Email "]}`))
	assert.ErrorIs(t, err, FileIsInvalid)
	assert.Contains(t, err.Error(), `email entry "not-an-email" is not an email address`)
}

func TestValidateEmail(t *testing.T) {
	testCases := []struct {
		email   string
		wantErr string
	}{
		{"me@example.com", ""},
		{"first.last+tag@sub.example.co", ""},
		{"me", "is not an email address"},
		{"@example.com", "is not an email address"},
		{"me@", "is not an email address"},
		{"a@b@c", "is not an email address"},
		{"", "is not an email address"},
		{"me @example.com", "must not contain spaces"},
		{"me@exa\tmple.com", "must not contain spaces"},
	}

	for _, c := range testCases {
		t.Run(fmt.Sprintf("%q", c.email), func(t *testing.T) {
			err := validateEmail(c.email)
			if c.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.Error(t, err)
			assert.Contains(t, err.Error(), c.wantErr)
		})
	}
}

func TestLoadEmails(t *testing.T) {
	testCases := []struct {
		name    string
		content string
		want    []string
	}{
		{"missing key", `{"repositories": []}`, []string{}},
		{"empty list", `{"emails": []}`, []string{}},
		{"trims and lowercases", `{"emails": ["  John.Doe@Example.com "]}`, []string{"john.doe@example.com"}},
		{"drops duplicates ignoring case", `{"emails": ["me@x.com", "ME@X.COM", "Me@x.com"]}`, []string{"me@x.com"}},
		{"drops blanks", `{"emails": ["", "   ", "me@x.com"]}`, []string{"me@x.com"}},
		{"keeps order", `{"emails": ["b@x.com", "a@x.com"]}`, []string{"b@x.com", "a@x.com"}},
	}

	for _, c := range testCases {
		t.Run(c.name, func(t *testing.T) {
			filePath := writeFile(t, c.content)

			got, err := Load(filePath)
			assert.NoError(t, err)
			assert.True(t, got.Emails != nil, "emails is never nil")
			assert.SliceEqual(t, got.Emails, c.want)
			assert.Equal(t, readFile(t, filePath), c.content, "Load does not rewrite the file")
		})
	}
}

func TestLoadMigratesLineFormatWithEmptyEmails(t *testing.T) {
	filePath := writeFile(t, "/git/a\n/git/b\n")

	got, err := Load(filePath)
	assert.NoError(t, err)
	assert.True(t, got.Emails != nil, "emails is never nil")
	assert.Contains(t, readFile(t, filePath), `"emails": []`)
}

func TestConfigAddEmail(t *testing.T) {
	t.Run("adds trimmed and lowercased", func(t *testing.T) {
		var cfg Config
		added, err := cfg.AddEmail("  John.Doe@Example.com ")
		assert.NoError(t, err)
		assert.True(t, added, "added")
		assert.SliceEqual(t, cfg.Emails, []string{"john.doe@example.com"})
	})

	t.Run("duplicate in another case is not added", func(t *testing.T) {
		cfg := Config{Emails: []string{"me@x.com"}}
		added, err := cfg.AddEmail("ME@X.com")
		assert.NoError(t, err)
		assert.True(t, !added, "not added")
		assert.SliceEqual(t, cfg.Emails, []string{"me@x.com"})
	})

	t.Run("appends after existing", func(t *testing.T) {
		cfg := Config{Emails: []string{"a@x.com"}}
		added, err := cfg.AddEmail("b@x.com")
		assert.NoError(t, err)
		assert.True(t, added, "added")
		assert.SliceEqual(t, cfg.Emails, []string{"a@x.com", "b@x.com"})
	})

	t.Run("invalid is rejected and nothing changes", func(t *testing.T) {
		cfg := Config{Emails: []string{"a@x.com"}}
		added, err := cfg.AddEmail("not-an-email")
		assert.Error(t, err)
		assert.True(t, !added, "not added")
		assert.SliceEqual(t, cfg.Emails, []string{"a@x.com"})
	})
}

func TestConfigRemoveEmail(t *testing.T) {
	t.Run("removes a match in another case", func(t *testing.T) {
		cfg := Config{Emails: []string{"a@x.com", "b@x.com", "c@x.com"}}
		assert.True(t, cfg.RemoveEmail(" A@X.COM "), "removed")
		assert.SliceEqual(t, cfg.Emails, []string{"b@x.com", "c@x.com"})
	})

	t.Run("no match changes nothing", func(t *testing.T) {
		cfg := Config{Emails: []string{"a@x.com"}}
		assert.True(t, !cfg.RemoveEmail("z@x.com"), "nothing removed")
		assert.SliceEqual(t, cfg.Emails, []string{"a@x.com"})
	})

	t.Run("empty list", func(t *testing.T) {
		var cfg Config
		assert.True(t, !cfg.RemoveEmail("a@x.com"), "nothing removed")
	})

	t.Run("saved file has no blank entry", func(t *testing.T) {
		filePath := filepath.Join(t.TempDir(), "config")
		cfg := Config{Emails: []string{"a@x.com", "b@x.com"}}
		cfg.RemoveEmail("a@x.com")
		assert.NoError(t, Save(filePath, cfg))
		assert.Contains(t, readFile(t, filePath), "\"emails\": [\n    \"b@x.com\"\n  ]")
	})
}

func TestLoadHeatmapDefaults(t *testing.T) {
	want, err := color.NewPalette(nil, "")
	assert.NoError(t, err)

	for _, content := range []string{
		`{"repositories": []}`,
		`{"heatmap": null}`,
		`{"heatmap": {}}`,
		`{"heatmap": {"levels": null}}`,
	} {
		cfg, err := Load(writeFile(t, content))
		assert.NoError(t, err, "%s", content)
		got, err := cfg.Heatmap.Palette()
		assert.NoError(t, err, "%s", content)
		for _, val := range []int{0, 1, 5, 10} {
			assert.Equal(t, got.Escape(val, false), want.Escape(val, false), "%s, val %d", content, val)
		}
		assert.Equal(t, got.Escape(1, true), want.Escape(1, true), "%s, today", content)
	}
}

func TestLoadHeatmapTodayKeepsDefaultLevels(t *testing.T) {
	cfg, err := Load(writeFile(t, `{"heatmap": {"today": "blue"}}`))
	assert.NoError(t, err)
	palette, err := cfg.Heatmap.Palette()
	assert.NoError(t, err)
	assert.Equal(t, palette.Escape(5, false), "\033[1;30;43m")
	assert.Equal(t, palette.Escape(5, true), "\033[1;37;44m")
}

func TestHeatmapSurvivesSaveAndLoad(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "config")
	want := Heatmap{Levels: []color.Level{{From: 1, Color: "22"}, {From: 3, Color: "Green"}}, Today: "red"}
	assert.NoError(t, Save(filePath, Config{Heatmap: want}))

	got, err := Load(filePath)
	assert.NoError(t, err)
	assert.SliceEqual(t, got.Heatmap.Levels, want.Levels)
	assert.Equal(t, got.Heatmap.Today, want.Today)
}
