package stat

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/go-git/go-git/v6/plumbing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
	"github.com/samarth-sangam/go-git-local-stats/internal/commitcache"
	"github.com/samarth-sangam/go-git-local-stats/internal/testenv"
)

func memoryCache(t *testing.T) *commitcache.Cache {
	t.Helper()
	cache, err := commitcache.Open("", "")
	assert.NoError(t, err)
	return cache
}

func removeObject(t *testing.T, dir string, hash plumbing.Hash) {
	t.Helper()
	name := hash.String()
	assert.NoError(t, os.Remove(filepath.Join(dir, ".git", "objects", name[:2], name[2:])))
}

func TestSecondRunReadsFromCache(t *testing.T) {
	logs := captureLogs(t)
	cacheDir := t.TempDir()
	dir, repo := initRepo(t)
	base := commitWithParents(t, repo, "base")
	tip := commitWithParents(t, repo, "tip", base)
	emails, repos := []string{"me@example.com"}, []string{dir}

	counts := getCommitsFromRepositoriesBy(emails, repos, currentWindow, false, cacheDir).repos
	assert.SliceEqual(t, counts, []int{2})

	removeObject(t, dir, base)
	removeObject(t, dir, tip)

	counts = getCommitsFromRepositoriesBy(emails, repos, currentWindow, false, cacheDir).repos
	assert.SliceEqual(t, counts, []int{2})
	assert.Equal(t, logs.String(), "")
}

func TestCacheNeverChangesCounts(t *testing.T) {
	const me, other = "me@example.com", "Other@Example.com"
	cacheDir := t.TempDir()
	dir, repo := initRepo(t)
	commitAs(t, repo, me, fixedNow.AddDate(0, 0, -300))
	commitAs(t, repo, other, fixedNow.AddDate(0, 0, -20))
	commitAs(t, repo, me, fixedNow.AddDate(0, 0, -10))

	check := func(name, email string, days, back int, allBranches bool, want int) {
		t.Helper()
		w := newWindow(fixedNow, back, days)
		total := getCommitsFromRepositoriesBy([]string{email}, []string{dir}, w, allBranches, cacheDir)
		cached, counts := total.daily, total.repos
		plain := getCommitsFromRepositoriesBy([]string{email}, []string{dir}, w, allBranches, "").daily
		assert.MapEqual(t, cached, plain, "%s", name)
		assert.SliceEqual(t, counts, []int{want}, "%s", name)
	}

	check("short window", me, 15, 0, false, 1)
	check("longer window", me, MaxDays, 0, false, 2)
	check("other email", other, MaxDays, 0, false, 1)
	check("older page", me, DefaultDays, 1, false, 1)

	head, err := repo.Head()
	assert.NoError(t, err)
	commitAs(t, repo, me, fixedNow.AddDate(0, 0, -1))
	check("new commit", me, DefaultDays, 0, false, 2)

	latest, err := repo.Head()
	assert.NoError(t, err)
	setRef(t, repo, "refs/heads/feature", latest.Hash())
	setRef(t, repo, head.Name().String(), head.Hash())
	check("after reset", me, DefaultDays, 0, false, 1)
	check("all branches", me, DefaultDays, 0, true, 2)
	check("checked-out branch again", me, DefaultDays, 0, false, 1)
}

func TestCacheProblemsAreOnlyWarnings(t *testing.T) {
	setup := func(t *testing.T) string {
		dir, repo := initRepo(t)
		commitWithParents(t, repo, "commit")
		return dir
	}

	t.Run("folder cannot be used", func(t *testing.T) {
		logs := captureLogs(t)
		dir := setup(t)
		file := filepath.Join(t.TempDir(), "file")
		assert.NoError(t, os.WriteFile(file, nil, 0o600))

		counts := getCommitsFromRepositoriesBy([]string{"me@example.com"}, []string{dir}, currentWindow, false, filepath.Join(file, "cache")).repos
		assert.SliceEqual(t, counts, []int{1})
		assert.Contains(t, logs.String(), "Could not use the commit cache for "+testenv.LogText(dir))
	})

	t.Run("damaged file is replaced", func(t *testing.T) {
		logs := captureLogs(t)
		dir, cacheDir := setup(t), t.TempDir()
		stats := func() {
			t.Helper()
			counts := getCommitsFromRepositoriesBy([]string{"me@example.com"}, []string{dir}, currentWindow, false, cacheDir).repos
			assert.SliceEqual(t, counts, []int{1})
		}
		stats()
		files, err := filepath.Glob(filepath.Join(cacheDir, "*.gob"))
		assert.NoError(t, err)
		assert.RequireEqual(t, len(files), 1)
		assert.NoError(t, os.WriteFile(files[0], []byte("damaged"), 0o600))

		stats()
		assert.Contains(t, logs.String(), "Could not use the commit cache for "+testenv.LogText(dir))

		logs.Reset()
		stats()
		assert.Equal(t, logs.String(), "")
	})
}
