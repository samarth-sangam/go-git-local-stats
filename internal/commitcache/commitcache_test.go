package commitcache

import (
	"bytes"
	"encoding/gob"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-git/go-git/v6/plumbing"
	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
)

const repo = "/some/repo"

func hashOf(c string) plumbing.Hash { return plumbing.NewHash(strings.Repeat(c, 40)) }

func TestSaveAndReopen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested")
	want := map[plumbing.Hash]Commit{
		hashOf("a"): {Email: "me@example.com", Author: 1, Committer: 2},
		hashOf("b"): {Email: "you@example.com", Author: -3, Committer: 4, Parents: []plumbing.Hash{hashOf("a")}},
		hashOf("c"): {Email: "me@example.com", Author: 5, Committer: 6, Parents: []plumbing.Hash{hashOf("b"), hashOf("a")}},
	}
	c, err := Open(dir, repo)
	assert.NoError(t, err)
	for h, commit := range want {
		c.Put(h, commit)
	}
	assert.NoError(t, c.Save())

	reopened, err := Open(dir, repo)
	assert.NoError(t, err)
	assert.Equal(t, len(reopened.commits), len(want))
	for h, w := range want {
		got, ok := reopened.Get(h)
		assert.Equal(t, ok, true)
		assert.SliceEqual(t, got.Parents, w.Parents)
		assert.Equal(t, got.Email, w.Email)
		assert.Equal(t, got.Author, w.Author)
		assert.Equal(t, got.Committer, w.Committer)
	}
	entries, err := os.ReadDir(dir)
	assert.NoError(t, err)
	assert.Equal(t, len(entries), 1, "no temp files left")

	assert.NoError(t, Remove(dir, repo))
	assert.NoError(t, Remove(dir, repo), "already removed")
	_, err = os.Stat(cachePath(dir, repo))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestInvalidFileGivesEmptyUsableCache(t *testing.T) {
	encoded := func(f cacheFile) []byte {
		var b bytes.Buffer
		assert.NoError(t, gob.NewEncoder(&b).Encode(f))
		return b.Bytes()
	}
	h := hashOf("a").Bytes()
	valid := encoded(cacheFile{Version: version, Emails: []string{"a@b"}, Commits: []fileCommit{{Hash: h}}})
	cases := map[string][]byte{
		"empty":           {},
		"garbage":         []byte("not a gob"),
		"truncated":       valid[:len(valid)-5],
		"other version":   encoded(cacheFile{Version: version + 1}),
		"bad hash":        encoded(cacheFile{Version: version, Emails: []string{"a@b"}, Commits: []fileCommit{{Hash: h[:5]}}}),
		"bad parent":      encoded(cacheFile{Version: version, Emails: []string{"a@b"}, Commits: []fileCommit{{Hash: h, Parents: [][]byte{h[:5]}}}}),
		"bad email index": encoded(cacheFile{Version: version, Commits: []fileCommit{{Hash: h, Email: 7}}}),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			assert.NoError(t, os.WriteFile(cachePath(dir, repo), data, 0o600))
			c, err := Open(dir, repo)
			assert.Error(t, err)
			_, ok := c.Get(hashOf("a"))
			assert.Equal(t, ok, false)
			c.Put(hashOf("b"), Commit{Email: "a@b"})
			assert.NoError(t, c.Save())
			c, err = Open(dir, repo)
			assert.NoError(t, err)
			_, ok = c.Get(hashOf("b"))
			assert.Equal(t, ok, true)
		})
	}
}

func TestEmptyDirStaysInMemory(t *testing.T) {
	c, err := Open("", repo)
	assert.NoError(t, err)
	c.Put(hashOf("a"), Commit{})
	assert.NoError(t, c.Save())
	assert.NoError(t, Remove("", repo))
}
