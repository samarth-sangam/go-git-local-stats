package gitconfig

import (
	"github.com/go-git/go-git/v6/config"
	"github.com/go-git/go-git/v6/x/plugin"
)

type GitErr string

func (e GitErr) Error() string {
	return string(e)
}

const (
	EmailNotConfigured = GitErr("git user.email is not configured globally")
)

func GitEmail() (string, error) {
	src, err := plugin.Get(plugin.ConfigLoader())
	if err != nil {
		return "", err
	}

	storer, err := src.Load(config.GlobalScope)
	if err != nil {
		return "", err
	}

	cfg, err := storer.Config()
	if err != nil {
		return "", err
	}

	if cfg.User.Email == "" {
		return "", EmailNotConfigured
	}

	return cfg.User.Email, nil
}
