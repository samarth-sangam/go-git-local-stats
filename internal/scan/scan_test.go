package scan

import (
	"bytes"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/go-git/go-git/v6"
	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
	"github.com/samarth-sangam/go-git-local-stats/internal/config"
	"github.com/samarth-sangam/go-git-local-stats/internal/testenv"
)

func savedConfig(t *testing.T) config.Config {
	t.Helper()
	file, err := config.GetDefaultFile()
	assert.NoError(t, err)
	cfg, err := config.Load(file)
	assert.NoError(t, err)
	return cfg
}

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
	excludeFolders := config.DefaultExclude()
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
		got, err := GetRepositoriesRecursively(root, excludeFolders, out)
		assert.NoError(t, err)
		assert.SliceEqual(t, got, expected)
		assert.Equal(t, out.String(), strings.Join(expected, "\n")+"\n", "output")
	})

	t.Run("no repositories", func(t *testing.T) {
		got, err := GetRepositoriesRecursively(t.TempDir(), excludeFolders, io.Discard)
		assert.NoError(t, err)
		assert.True(t, got != nil, "result should be non-nil")
		assert.Equal(t, len(got), 0, "len")
	})

	t.Run("exclude list", func(t *testing.T) {
		cases := []struct {
			name    string
			exclude []string
			want    []string
		}{
			{"custom list replaces defaults", []string{"build"}, []string{"app", "node_modules/pkg", "vendor/lib"}},
			{"empty list skips nothing", []string{}, []string{"app", "build/x", "node_modules/pkg", "vendor/lib"}},
			{"nil list skips nothing", nil, []string{"app", "build/x", "node_modules/pkg", "vendor/lib"}},
			{"matching is case-sensitive", []string{"Vendor", "BUILD"}, []string{"app", "build/x", "node_modules/pkg", "vendor/lib"}},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				root := t.TempDir()
				for _, repo := range []string{"app", "build/x", "node_modules/pkg", "vendor/lib"} {
					assert.NoError(t, os.MkdirAll(filepath.Join(root, repo, ".git"), 0755))
				}

				got, err := GetRepositoriesRecursively(root, c.exclude, io.Discard)
				assert.NoError(t, err)

				want := make([]string, len(c.want))
				for i, repo := range c.want {
					want[i] = filepath.Join(root, repo)
				}
				assert.SliceEqual(t, got, want)
			})
		}
	})

	t.Run("root folder is scanned even if its name is excluded", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "vendor")
		assert.NoError(t, os.MkdirAll(filepath.Join(root, "proj", ".git"), 0755))
		assert.NoError(t, os.MkdirAll(filepath.Join(root, "inner", "vendor", "lib", ".git"), 0755))

		got, err := GetRepositoriesRecursively(root, excludeFolders, io.Discard)
		assert.NoError(t, err)
		assert.SliceEqual(t, got, []string{filepath.Join(root, "proj")}, "nested vendor is still skipped")
	})

	t.Run("non-existent folder", func(t *testing.T) {
		_, err := GetRepositoriesRecursively(filepath.Join(t.TempDir(), "does-not-exist"), excludeFolders, io.Discard)
		assert.ErrorIs(t, err, config.FileCannotBeAccessed)
		assert.ErrorIs(t, err, fs.ErrNotExist)
	})
}

func TestCacheFolder(t *testing.T) {
	testenv.SetHome(t, t.TempDir())

	root := t.TempDir()
	repo := filepath.Join(root, "proj")
	assert.NoError(t, os.MkdirAll(filepath.Join(repo, ".git"), 0755))

	out := &bytes.Buffer{}
	assert.NoError(t, CacheFolder(root, out))
	assert.Contains(t, out.String(), repo)
	assert.Contains(t, out.String(), "Successfully added")

	assert.NoError(t, CacheFolder(root, io.Discard), "second CacheFolder")

	assert.SliceEqual(t, savedConfig(t).Repositories, []string{repo})
}

func TestCacheFolderSavesAbsolutePath(t *testing.T) {
	testenv.SetHome(t, t.TempDir())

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

	assert.SliceEqual(t, savedConfig(t).Repositories, []string{repo})
}

func TestRemoveFolder(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	file, err := config.GetDefaultFile()
	assert.NoError(t, err)
	work, api, other := testenv.Abs(t, "/git/work"), testenv.Abs(t, "/git/work/api"), testenv.Abs(t, "/git/other")
	assert.NoError(t, config.Save(file, config.Config{Repositories: []string{api, other}}))

	assert.Error(t, RemoveFolder(work, false, "", io.Discard))

	out := &bytes.Buffer{}
	assert.NoError(t, RemoveFolder(work, true, "", out))
	assert.Contains(t, out.String(), "Successfully removed 1")

	assert.SliceEqual(t, savedConfig(t).Repositories, []string{other})
}

func TestRemoveFolderRelativePath(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	t.Chdir(t.TempDir())
	repo, err := filepath.Abs("proj")
	assert.NoError(t, err)
	file, err := config.GetDefaultFile()
	assert.NoError(t, err)
	assert.NoError(t, config.Save(file, config.Config{Repositories: []string{repo, "old", "/git/other"}}))

	assert.NoError(t, RemoveFolder("proj", false, "", io.Discard))
	assert.NoError(t, RemoveFolder("old", false, "", io.Discard))

	assert.SliceEqual(t, savedConfig(t).Repositories, []string{"/git/other"})
}

func TestSplitRepos(t *testing.T) {
	work, api, workshop := testenv.Abs(t, "/git/work"), testenv.Abs(t, "/git/work/api"), testenv.Abs(t, "/git/workshop")
	saved := []string{work, api, workshop}

	kept, removed := splitRepos(saved, work, work, false)
	assert.SliceEqual(t, kept, []string{api, workshop})
	assert.SliceEqual(t, removed, []string{work})

	kept, removed = splitRepos(saved, work, work, true)
	assert.SliceEqual(t, kept, []string{workshop})
	assert.SliceEqual(t, removed, []string{work, api})
}

func TestCacheFolderAndRemoveKeepExclude(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	file, err := config.GetDefaultFile()
	assert.NoError(t, err)
	assert.NoError(t, config.Save(file, config.Config{
		Repositories: []string{"/git/a"},
		Exclude:      []string{"build"},
	}))

	root := t.TempDir()
	repo := filepath.Join(root, "proj")
	assert.NoError(t, os.MkdirAll(filepath.Join(repo, ".git"), 0755))

	assert.NoError(t, CacheFolder(root, io.Discard))
	got, err := config.Load(file)
	assert.NoError(t, err)
	assert.SliceEqual(t, got.Repositories, []string{"/git/a", repo}, "after add")
	assert.SliceEqual(t, got.Exclude, []string{"build"}, "exclude after add")

	assert.NoError(t, RemoveFolder("/git/a", false, "", io.Discard))
	got, err = config.Load(file)
	assert.NoError(t, err)
	assert.SliceEqual(t, got.Repositories, []string{repo}, "after remove")
	assert.SliceEqual(t, got.Exclude, []string{"build"}, "exclude after remove")
}

func TestCacheFolderMigratesLineFormat(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	file, err := config.GetDefaultFile()
	assert.NoError(t, err)
	assert.NoError(t, os.WriteFile(file, []byte("/git/old\n"), 0600))

	root := t.TempDir()
	repo := filepath.Join(root, "proj")
	assert.NoError(t, os.MkdirAll(filepath.Join(repo, ".git"), 0755))

	assert.NoError(t, CacheFolder(root, io.Discard))

	raw, err := os.ReadFile(file)
	assert.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(raw), "{"), "file should be JSON")

	got, err := config.Load(file)
	assert.NoError(t, err)
	assert.SliceEqual(t, got.Repositories, []string{"/git/old", repo})
	assert.SliceEqual(t, got.Exclude, config.DefaultExclude())
}

func TestCacheFolderStopsOnInvalidConfig(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	file, err := config.GetDefaultFile()
	assert.NoError(t, err)
	invalid := `{"repositories": [`
	assert.NoError(t, os.WriteFile(file, []byte(invalid), 0600))

	out := &bytes.Buffer{}
	err = CacheFolder(t.TempDir(), out)
	assert.ErrorIs(t, err, config.FileIsInvalid)
	assert.Equal(t, out.String(), "", "nothing printed before the error")

	raw, err := os.ReadFile(file)
	assert.NoError(t, err)
	assert.Equal(t, string(raw), invalid, "file unchanged")
}

func TestCacheFolderUsesConfiguredExclude(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	file, err := config.GetDefaultFile()
	assert.NoError(t, err)
	assert.NoError(t, config.Save(file, config.Config{Exclude: []string{"build"}}))

	root := t.TempDir()
	for _, repo := range []string{"app", "build/x", "node_modules/y"} {
		assert.NoError(t, os.MkdirAll(filepath.Join(root, repo, ".git"), 0755))
	}

	assert.NoError(t, CacheFolder(root, io.Discard))

	assert.SliceEqual(t, savedConfig(t).Repositories, []string{
		filepath.Join(root, "app"),
		filepath.Join(root, "node_modules", "y"),
	})
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })

	logs := &bytes.Buffer{}
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
	return logs
}

func makeUnreadable(t *testing.T, path string) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("folder permissions are not enforced here")
	}
	assert.NoError(t, os.Chmod(path, 0))
	t.Cleanup(func() { _ = os.Chmod(path, 0755) })
}

func TestCacheFolderSkipsUnreadableFolder(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	root := t.TempDir()
	for _, repo := range []string{"a", "locked/hidden", "z"} {
		assert.NoError(t, os.MkdirAll(filepath.Join(root, repo, ".git"), 0755))
	}
	locked := filepath.Join(root, "locked")
	makeUnreadable(t, locked)
	logs := captureLogs(t)

	out := &bytes.Buffer{}
	assert.NoError(t, CacheFolder(root, out))

	assert.SliceEqual(t, savedConfig(t).Repositories, []string{
		filepath.Join(root, "a"),
		filepath.Join(root, "z"),
	})
	assert.Contains(t, logs.String(), "Skipping folder "+testenv.LogText(locked))
	assert.Contains(t, out.String(), "Successfully added 2 (0 already saved)")
}

func TestCacheFolderUnreadableRoot(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	file, err := config.GetDefaultFile()
	assert.NoError(t, err)
	assert.NoError(t, config.Save(file, config.Config{Repositories: []string{"/git/old"}}))

	root := t.TempDir()
	makeUnreadable(t, root)

	err = CacheFolder(root, io.Discard)
	assert.ErrorIs(t, err, config.FileCannotBeAccessed)
	assert.ErrorIs(t, err, fs.ErrPermission)
	assert.SliceEqual(t, savedConfig(t).Repositories, []string{"/git/old"}, "saved list unchanged")
}

func TestCacheFolderReportsCounts(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	root := t.TempDir()

	out := &bytes.Buffer{}
	assert.NoError(t, CacheFolder(root, out))
	assert.Contains(t, out.String(), "No repositories found")

	assert.NoError(t, os.MkdirAll(filepath.Join(root, "a", ".git"), 0755))
	assert.NoError(t, CacheFolder(root, io.Discard))
	assert.NoError(t, os.MkdirAll(filepath.Join(root, "b", ".git"), 0755))

	out.Reset()
	assert.NoError(t, CacheFolder(root, out))
	assert.Contains(t, out.String(), "Successfully added 1 (1 already saved)")

	out.Reset()
	assert.NoError(t, CacheFolder(root, out))
	assert.Contains(t, out.String(), "Nothing new to add (2 already saved)")
}

func TestCacheFolderFollowsSymlinkedRoot(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	target := t.TempDir()
	assert.NoError(t, os.MkdirAll(filepath.Join(target, "proj", ".git"), 0755))

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}

	assert.NoError(t, CacheFolder(link, io.Discard))
	assert.SliceEqual(t, savedConfig(t).Repositories, []string{filepath.Join(link, "proj")})

	assert.NoError(t, RemoveFolder(link, true, "", io.Discard))
	assert.SliceEqual(t, savedConfig(t).Repositories, []string{})
}

func TestSymlinkedRootIsScannedEvenIfItsNameIsExcluded(t *testing.T) {
	target := t.TempDir()
	assert.NoError(t, os.MkdirAll(filepath.Join(target, "proj", ".git"), 0755))

	link := filepath.Join(t.TempDir(), "vendor")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}

	got, err := GetRepositoriesRecursively(link, config.DefaultExclude(), io.Discard)
	assert.NoError(t, err)
	assert.SliceEqual(t, got, []string{filepath.Join(link, "proj")})
}

func TestCacheFolderUnreadableSymlinkedRoot(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}
	makeUnreadable(t, target)

	err := CacheFolder(link, io.Discard)
	assert.ErrorIs(t, err, config.FileCannotBeAccessed)
	assert.ErrorIs(t, err, fs.ErrPermission)
}

func TestSymlinkInsideFolderIsNotFollowed(t *testing.T) {
	target := t.TempDir()
	assert.NoError(t, os.MkdirAll(filepath.Join(target, "outside", ".git"), 0755))

	root := t.TempDir()
	assert.NoError(t, os.MkdirAll(filepath.Join(root, "proj", ".git"), 0755))
	if err := os.Symlink(target, filepath.Join(root, "link")); err != nil {
		t.Skipf("cannot create symlinks here: %v", err)
	}

	got, err := GetRepositoriesRecursively(root, config.DefaultExclude(), io.Discard)
	assert.NoError(t, err)
	assert.SliceEqual(t, got, []string{filepath.Join(root, "proj")})
}

func linkRepository(t *testing.T, path, store, gitdir string) {
	t.Helper()
	repo, err := git.PlainInit(store, true)
	assert.NoError(t, err)
	assert.NoError(t, repo.Close())
	writeGitFile(t, path, "gitdir: "+gitdir+"\n")
}

func writeGitFile(t *testing.T, path, content string) {
	t.Helper()
	assert.NoError(t, os.MkdirAll(path, 0755))
	assert.NoError(t, os.WriteFile(filepath.Join(path, ".git"), []byte(content), 0600))
}

func TestGitFileRepositoriesAreFound(t *testing.T) {
	root := t.TempDir()
	stores := t.TempDir()

	absolute := filepath.Join(stores, "absolute")
	linkRepository(t, filepath.Join(root, "absolute"), absolute, absolute)

	super := filepath.Join(root, "super")
	linkRepository(t, filepath.Join(super, "sub"), filepath.Join(super, ".git", "modules", "sub"), "../.git/modules/sub")

	assert.NoError(t, os.MkdirAll(filepath.Join(super, "sub", "nested", ".git"), 0755))

	got, err := GetRepositoriesRecursively(root, config.DefaultExclude(), io.Discard)
	assert.NoError(t, err)
	assert.SliceEqual(t, got, []string{
		filepath.Join(root, "absolute"),
		super,
		filepath.Join(super, "sub"),
		filepath.Join(super, "sub", "nested"),
	})
}

func TestBrokenGitFileIsSkipped(t *testing.T) {
	cases := []struct {
		name    string
		content string
	}{
		{"missing target", "gitdir: does-not-exist\n"},
		{"not a gitdir line", "hello\n"},
		{"empty file", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			broken := filepath.Join(root, "broken")
			writeGitFile(t, broken, c.content)
			for _, repo := range []string{"broken/nested", "z"} {
				assert.NoError(t, os.MkdirAll(filepath.Join(root, repo, ".git"), 0755))
			}
			logs := captureLogs(t)

			got, err := GetRepositoriesRecursively(root, config.DefaultExclude(), io.Discard)
			assert.NoError(t, err)
			assert.SliceEqual(t, got, []string{filepath.Join(broken, "nested"), filepath.Join(root, "z")})
			assert.Contains(t, logs.String(), "Skipping repository "+testenv.LogText(broken))
		})
	}
}

func TestCacheFolderAddsGitFileRepositoryDirectly(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	root := filepath.Join(t.TempDir(), "worktree")
	store := filepath.Join(t.TempDir(), "store")
	linkRepository(t, root, store, store)

	assert.NoError(t, CacheFolder(root, io.Discard))
	assert.SliceEqual(t, savedConfig(t).Repositories, []string{root})
}

func initBare(t *testing.T, path string) {
	t.Helper()
	repo, err := git.PlainInit(path, true)
	assert.NoError(t, err)
	assert.NoError(t, repo.Close())
}

func TestBareRepositoriesAreFound(t *testing.T) {
	root := t.TempDir()
	bare := filepath.Join(root, "bare.git")
	initBare(t, bare)
	initBare(t, filepath.Join(root, "vendor", "lib.git"))
	assert.NoError(t, os.MkdirAll(filepath.Join(bare, "worktree", ".git"), 0755))
	assert.NoError(t, os.MkdirAll(filepath.Join(root, "z", ".git"), 0755))

	got, err := GetRepositoriesRecursively(root, config.DefaultExclude(), io.Discard)
	assert.NoError(t, err)
	assert.SliceEqual(t, got, []string{
		bare,
		filepath.Join(bare, "worktree"),
		filepath.Join(root, "z"),
	})
}

func TestBareRepositoryWithWorktreeConfig(t *testing.T) {
	root := t.TempDir()
	initBare(t, root)
	settings := "[core]\n\trepositoryformatversion = 1\n[extensions]\n\tworktreeConfig = true\n"
	assert.NoError(t, os.WriteFile(filepath.Join(root, "config"), []byte(settings), 0600))
	assert.NoError(t, os.WriteFile(filepath.Join(root, "config.worktree"), []byte("[core]\n\tbare = true\n"), 0600))

	got, err := GetRepositoriesRecursively(root, nil, io.Discard)
	assert.NoError(t, err)
	assert.SliceEqual(t, got, []string{root})
}

func TestNonBareGitDataIsNotFound(t *testing.T) {
	root := t.TempDir()

	store := filepath.Join(root, "store")
	initBare(t, store)
	assert.NoError(t, os.WriteFile(filepath.Join(store, "config"), []byte("[core]\n\tbare = false\n"), 0600))

	project := filepath.Join(root, "project")
	assert.NoError(t, os.MkdirAll(filepath.Join(project, "refs"), 0755))
	assert.NoError(t, os.WriteFile(filepath.Join(project, "HEAD"), nil, 0600))
	logs := captureLogs(t)

	got, err := GetRepositoriesRecursively(root, nil, io.Discard)
	assert.NoError(t, err)
	assert.SliceEqual(t, got, []string{})
	assert.Equal(t, logs.String(), "", "warnings")
}

func TestBrokenBareRepositoryIsSkipped(t *testing.T) {
	root := t.TempDir()
	broken := filepath.Join(root, "broken.git")
	initBare(t, broken)
	assert.NoError(t, os.WriteFile(filepath.Join(broken, "config"), []byte("[core\n"), 0600))
	assert.NoError(t, os.MkdirAll(filepath.Join(root, "z", ".git"), 0755))
	logs := captureLogs(t)

	got, err := GetRepositoriesRecursively(root, nil, io.Discard)
	assert.NoError(t, err)
	assert.SliceEqual(t, got, []string{filepath.Join(root, "z")})
	assert.Contains(t, logs.String(), "Skipping repository "+testenv.LogText(broken))
}

func TestCacheFolderAddsBareRepositoryDirectly(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	root := filepath.Join(t.TempDir(), "bare.git")
	initBare(t, root)

	assert.NoError(t, CacheFolder(root, io.Discard))
	assert.SliceEqual(t, savedConfig(t).Repositories, []string{root})
}
