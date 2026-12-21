package scan

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
)

func TestMergeRepos(t *testing.T) {
	testCases := []struct {
		name     string
		existing []string
		new      []string
		expected []string
	}{
		{name: "Add to Empty list", existing: []string{}, new: []string{"repo1"}, expected: []string{"repo1"}},
		{name: "Order preserved", existing: []string{"repo1"}, new: []string{"repo2"}, expected: []string{"repo1", "repo2"}},
		{name: "Duplicate repo", existing: []string{"repo1"}, new: []string{"repo1"}, expected: []string{"repo1"}},
		{name: "Duplicate inside new repos", existing: []string{"repo1"}, new: []string{"repo2", "repo2"}, expected: []string{"repo1", "repo2"}},
		{name: "Nil existing", existing: nil, new: []string{"repo1"}, expected: []string{"repo1"}},
		{name: "existing and new are both nil", existing: nil, new: nil, expected: []string{}},
	}

	for _, c := range testCases {
		t.Run(c.name, func(t *testing.T) {
			assert.SliceEqual(t, mergeRepos(c.new, c.existing), c.expected)
		})
	}
}

func TestGetRepositoriesRecursively(t *testing.T) {
	t.Run("happy path", func(t *testing.T) {
		root := t.TempDir()
		tempFiles := []struct {
			filePath string
			file     bool
		}{
			{"projA/.git", false},
			{"projA/sub/.git", false},
			{"nested/projB/.git", false},
			{"node_modules/pkg/.git", false},
			{"vendor/lib/.git", false},
			{"plain_dir", false},
			{"projA/main.java", true},
			{"nested/projB/main.js", true},
		}
		for _, tempFile := range tempFiles {
			filePath := filepath.Join(root, tempFile.filePath)
			if tempFile.file {
				assert.NoError(t, os.WriteFile(filePath, nil, 0600), "create %s", filePath)
				continue
			}
			assert.NoError(t, os.MkdirAll(filePath, 0755), "create %s", filePath)
		}

		expected := []string{
			filepath.Join(root, "nested", "projB"),
			filepath.Join(root, "projA"),
			filepath.Join(root, "projA", "sub"),
		}

		out := &bytes.Buffer{}
		got, err := GetRepositoriesRecursively(root, out)
		assert.NoError(t, err)
		assert.SliceEqual(t, got, expected)
		assert.Equal(t, out.String(), strings.Join(expected, "\n")+"\n", "output")
	})

	t.Run("no repositories", func(t *testing.T) {
		got, err := GetRepositoriesRecursively(t.TempDir(), io.Discard)
		assert.NoError(t, err)
		assert.True(t, got != nil, "result should be non-nil")
		assert.Equal(t, len(got), 0, "len")
	})

	t.Run("non-existent folder", func(t *testing.T) {
		_, err := GetRepositoriesRecursively(filepath.Join(t.TempDir(), "does-not-exist"), io.Discard)
		assert.ErrorIs(t, err, FileCannotBeAccessed)
		assert.ErrorIs(t, err, fs.ErrNotExist)
	})
}

func TestParseAndUpdateRepos(t *testing.T) {
	t.Run("Missing file is created with 0600", func(t *testing.T) {
		filePath := filepath.Join(t.TempDir(), "repos")
		got, err := ParseFile(filePath)
		assert.NoError(t, err)
		assert.Equal(t, len(got), 0, "repos")

		info, err := os.Stat(filePath)
		assert.NoError(t, err, "file should be created")
		assert.Equal(t, info.Mode().Perm(), fs.FileMode(0600), "permissions")
	})

	t.Run("Update the repos", func(t *testing.T) {
		filePath := filepath.Join(t.TempDir(), "repos")
		expected := []string{"/path/a", "/path/b"}
		assert.NoError(t, UpdateReposToFile(filePath, expected))

		got, err := ParseFile(filePath)
		assert.NoError(t, err)
		assert.SliceEqual(t, got, expected)
	})

	t.Run("Blank and whitespace lines are skipped and lines are trimmed", func(t *testing.T) {
		filePath := filepath.Join(t.TempDir(), "repos")
		assert.NoError(t, os.WriteFile(filePath, []byte("\n  /path/a  \n   \n/path/b\n\n"), 0600))

		got, err := ParseFile(filePath)
		assert.NoError(t, err)
		assert.SliceEqual(t, got, []string{"/path/a", "/path/b"})
	})
}

func TestAddRepositoriesToFile(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "repos")

	assert.NoError(t, AddRepositoriesToFile(filePath, []string{"/path/a", "/path/b"}), "first add")
	assert.NoError(t, AddRepositoriesToFile(filePath, []string{"/path/b", "/path/c"}), "second add")

	got, err := ParseFile(filePath)
	assert.NoError(t, err)
	assert.SliceEqual(t, got, []string{"/path/a", "/path/b", "/path/c"})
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
	t.Run("OpenFile in missing directory", func(t *testing.T) {
		_, err := OpenFile(filepath.Join(t.TempDir(), "missing", "repos"))
		assert.ErrorIs(t, err, FileCannotBeCreated)
	})

	t.Run("OpenFile without permission", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignores file permissions")
		}
		filePath := filepath.Join(t.TempDir(), "repos")
		assert.NoError(t, os.WriteFile(filePath, nil, 0400))

		_, err := OpenFile(filePath)
		assert.ErrorIs(t, err, FileCannotBeAccessed)
		assert.ErrorIs(t, err, fs.ErrPermission)
	})

	t.Run("ParseFile propagates OpenFile error", func(t *testing.T) {
		_, err := ParseFile(filepath.Join(t.TempDir(), "missing", "repos"))
		assert.ErrorIs(t, err, FileCannotBeCreated)
	})

	t.Run("UpdateReposToFile in missing directory", func(t *testing.T) {
		err := UpdateReposToFile(filepath.Join(t.TempDir(), "missing", "repos"), []string{"/path/a"})
		assert.ErrorIs(t, err, FileCannotBeWritten)
	})

	t.Run("Is compares kinds by value", func(t *testing.T) {
		err := error(&FileError{Kind: FileCannotBeRead, Path: "/p", Err: io.ErrUnexpectedEOF})

		assert.ErrorIs(t, err, newFileErr("File cannot be read"), "equal kind")
		assert.NotErrorIs(t, err, FileCannotBeWritten, "different kind")
		assert.NotErrorIs(t, err, (*FileErr)(nil), "nil kind")
		assert.ErrorIs(t, err, io.ErrUnexpectedEOF, "Unwrap exposes the cause")
		assert.Equal(t, err.Error(), "File cannot be read (/p): unexpected EOF")
	})
}

func TestCacheFolderAndGetConfiguredRepos(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	root := t.TempDir()
	repo := filepath.Join(root, "proj")
	assert.NoError(t, os.MkdirAll(filepath.Join(repo, ".git"), 0755))

	out := &bytes.Buffer{}
	assert.NoError(t, CacheFolder(root, out))
	assert.Contains(t, out.String(), repo)
	assert.Contains(t, out.String(), "Successfully added")

	assert.NoError(t, CacheFolder(root, io.Discard), "second CacheFolder")

	got, err := GetConfiguredRepos()
	assert.NoError(t, err)
	assert.SliceEqual(t, got, []string{repo})
}

func TestCacheFolderSavesAbsolutePath(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	root := t.TempDir()
	nested := filepath.Join(root, "nested")
	repo := filepath.Join(nested, "proj")
	assert.NoError(t, os.MkdirAll(filepath.Join(repo, ".git"), 0755))

	t.Chdir(nested)
	out := &bytes.Buffer{}
	assert.NoError(t, CacheFolder(".", out))
	assert.Contains(t, out.String(), repo)
	assert.Contains(t, out.String(), "Successfully added")

	assert.NoError(t, CacheFolder(root, io.Discard), "second CacheFolder")

	got, err := GetConfiguredRepos()
	assert.NoError(t, err)
	assert.SliceEqual(t, got, []string{repo})
}

func TestRemoveFolder(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	file, err := GetDefaultFile()
	assert.NoError(t, err)
	assert.NoError(t, UpdateReposToFile(file, []string{"/git/work/api", "/git/other"}))

	assert.Error(t, RemoveFolder("/git/work", false, io.Discard))

	out := &bytes.Buffer{}
	assert.NoError(t, RemoveFolder("/git/work", true, out))
	assert.Contains(t, out.String(), "Successfully removed 1")

	got, err := GetConfiguredRepos()
	assert.NoError(t, err)
	assert.SliceEqual(t, got, []string{"/git/other"})
}

func TestRemoveFolderRelativePath(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	repo, err := filepath.Abs("proj")
	assert.NoError(t, err)
	file, err := GetDefaultFile()
	assert.NoError(t, err)
	assert.NoError(t, UpdateReposToFile(file, []string{repo, "old", "/git/other"}))

	assert.NoError(t, RemoveFolder("proj", false, io.Discard))
	assert.NoError(t, RemoveFolder("old", false, io.Discard))

	got, err := GetConfiguredRepos()
	assert.NoError(t, err)
	assert.SliceEqual(t, got, []string{"/git/other"})
}

func TestSplitRepos(t *testing.T) {
	saved := []string{"/git/work", "/git/work/api", "/git/workshop"}

	kept, removed := splitRepos(saved, "/git/work", "/git/work", false)
	assert.SliceEqual(t, kept, []string{"/git/work/api", "/git/workshop"})
	assert.SliceEqual(t, removed, []string{"/git/work"})

	kept, removed = splitRepos(saved, "/git/work", "/git/work", true)
	assert.SliceEqual(t, kept, []string{"/git/workshop"})
	assert.SliceEqual(t, removed, []string{"/git/work", "/git/work/api"})
}
