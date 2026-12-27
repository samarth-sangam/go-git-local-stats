package commitcache

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/go-git/go-git/v6/plumbing"
)

type Commit struct {
	Parents           []plumbing.Hash
	Email             string
	Author, Committer int64
}

const (
	version  = 1
	dirChmod = 0o700
	dirName  = "go-git-local-stats"
)

var errInvalid = errors.New("commit cache is invalid")

type Cache struct {
	path    string
	commits map[plumbing.Hash]Commit
	dirty   bool
}

type fileCommit struct {
	Hash              []byte
	Parents           [][]byte
	Email             uint32
	Author, Committer int64
}

type cacheFile struct {
	Version int
	Emails  []string
	Commits []fileCommit
}

func DefaultDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, dirName), nil
}

func cachePath(dir, repo string) string {
	sum := sha256.Sum256([]byte(repo))
	return filepath.Join(dir, hex.EncodeToString(sum[:])+".gob")
}

func Open(dir, repo string) (*Cache, error) {
	c := &Cache{commits: make(map[plumbing.Hash]Commit)}
	if dir == "" {
		return c, nil
	}
	c.path = cachePath(dir, repo)

	data, err := os.ReadFile(c.path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}

	commits, err := decode(data)
	if err != nil {
		return c, fmt.Errorf("%s: %w", c.path, err)
	}
	c.commits = commits
	return c, nil
}

func (c *Cache) Get(h plumbing.Hash) (Commit, bool) {
	commit, ok := c.commits[h]
	return commit, ok
}

func (c *Cache) Put(h plumbing.Hash, commit Commit) {
	c.commits[h] = commit
	c.dirty = true
}

func (c *Cache) Save() error {
	if c.path == "" || !c.dirty {
		return nil
	}

	dir := filepath.Dir(c.path)
	if err := os.MkdirAll(dir, dirChmod); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, "tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	err = gob.NewEncoder(tmp).Encode(c.encode())
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}

	if err := os.Rename(tmp.Name(), c.path); err != nil {
		return err
	}
	c.dirty = false
	return nil
}

func Remove(dir, repo string) error {
	if dir == "" {
		return nil
	}

	err := os.Remove(cachePath(dir, repo))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (c *Cache) encode() cacheFile {
	f := cacheFile{Version: version, Commits: make([]fileCommit, 0, len(c.commits))}
	emailIndex := make(map[string]uint32)

	for hash, commit := range c.commits {
		index, ok := emailIndex[commit.Email]
		if !ok {
			index = uint32(len(f.Emails))
			emailIndex[commit.Email] = index
			f.Emails = append(f.Emails, commit.Email)
		}

		fc := fileCommit{
			Hash:      hash.Bytes(),
			Email:     index,
			Author:    commit.Author,
			Committer: commit.Committer,
		}
		for _, parent := range commit.Parents {
			fc.Parents = append(fc.Parents, parent.Bytes())
		}
		f.Commits = append(f.Commits, fc)
	}

	return f
}

func decode(data []byte) (map[plumbing.Hash]Commit, error) {
	var f cacheFile
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&f); err != nil {
		return nil, err
	}
	if f.Version != version {
		return nil, fmt.Errorf("%w: version %d, want %d", errInvalid, f.Version, version)
	}

	commits := make(map[plumbing.Hash]Commit, len(f.Commits))
	for _, fc := range f.Commits {
		hash, ok := plumbing.FromBytes(fc.Hash)
		if !ok || int64(fc.Email) >= int64(len(f.Emails)) {
			return nil, errInvalid
		}

		commit := Commit{Email: f.Emails[fc.Email], Author: fc.Author, Committer: fc.Committer}
		for _, p := range fc.Parents {
			parent, ok := plumbing.FromBytes(p)
			if !ok {
				return nil, errInvalid
			}
			commit.Parents = append(commit.Parents, parent)
		}
		commits[hash] = commit
	}

	return commits, nil
}
