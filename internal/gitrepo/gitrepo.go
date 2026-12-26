package gitrepo

import (
	"path/filepath"

	"github.com/go-git/go-git/v6"
)

func Open(path string) (*git.Repository, error) {
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	return git.PlainOpen(realPath)
}
