package stat

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
)

func initShallowRepo(t *testing.T) (string, *git.Repository, func()) {
	t.Helper()
	dir, repo := initRepo(t)
	base := commitWithParents(t, repo, "base")
	boundary := commitWithParents(t, repo, "boundary", base)
	commitWithParents(t, repo, "tip", boundary)

	object, err := repo.Storer.EncodedObject(plumbing.CommitObject, base)
	assert.NoError(t, err)
	removeObject(t, dir, base)
	assert.NoError(t, repo.Storer.SetShallow([]plumbing.Hash{boundary}))

	return dir, repo, func() {
		t.Helper()
		_, err := repo.Storer.SetEncodedObject(object)
		assert.NoError(t, err)
		assert.NoError(t, os.Remove(filepath.Join(dir, ".git", "shallow")))
	}
}

func TestShallowCloneIsCounted(t *testing.T) {
	dir, _, _ := initShallowRepo(t)

	commits, err := populateCommits(map[string]struct{}{"me@example.com": {}}, dir, currentWindow, false, memoryCache(t))
	assert.NoError(t, err)
	assert.Equal(t, len(commits), 2, "boundary and tip")
}

func TestUnshallowedHistoryIsCountedWithSameCache(t *testing.T) {
	logs := captureLogs(t)
	cacheDir := t.TempDir()
	dir, _, unshallow := initShallowRepo(t)
	count := func() []int {
		return getCommitsFromRepositoriesBy([]string{"me@example.com"}, []string{dir}, currentWindow, false, cacheDir).repos
	}

	assert.SliceEqual(t, count(), []int{2}, "first run")
	assert.SliceEqual(t, count(), []int{2}, "cached run")

	unshallow()
	assert.SliceEqual(t, count(), []int{3}, "after unshallow")
	assert.Equal(t, logs.String(), "")
}

func TestShallowCloneStillReportsMissingCommits(t *testing.T) {
	dir, repo, _ := initShallowRepo(t)
	head, err := repo.Head()
	assert.NoError(t, err)
	missing := commitWithParents(t, repo, "missing", head.Hash())
	side := commitWithParents(t, repo, "side", missing)
	commitWithParents(t, repo, "merge", head.Hash(), side)
	removeObject(t, dir, missing)

	commits, err := populateCommits(map[string]struct{}{"me@example.com": {}}, dir, currentWindow, false, memoryCache(t))
	assert.ErrorIs(t, err, plumbing.ErrObjectNotFound)
	assert.Equal(t, len(commits), 4, "merge, side, tip and boundary")
}

func TestWorktreeOfShallowCloneIsCounted(t *testing.T) {
	dir, repo, _ := initShallowRepo(t)
	head, err := repo.Head()
	assert.NoError(t, err)
	setRef(t, repo, "refs/heads/feature", head.Hash())
	worktree := addWorktree(t, dir, "feature")

	commits, err := populateCommits(map[string]struct{}{"me@example.com": {}}, worktree, currentWindow, false, memoryCache(t))
	assert.NoError(t, err)
	assert.Equal(t, len(commits), 2, "boundary and tip")
}

func TestUnreadableShallowFileIsReported(t *testing.T) {
	dir, repo := initRepo(t)
	commitWithParents(t, repo, "commit")
	assert.NoError(t, os.WriteFile(filepath.Join(dir, ".git", "shallow"), []byte("damaged\n"), 0o600))

	_, err := populateCommits(map[string]struct{}{"me@example.com": {}}, dir, currentWindow, false, memoryCache(t))
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "read shallow commits")
}
