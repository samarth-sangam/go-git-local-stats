package emails

import (
	"fmt"
	"io"

	"github.com/samarth-sangam/go-git-local-stats/internal/config"
)

var NoSavedEmailMatches = config.NewFileErr("No saved email matches")

func AddEmail(email string, out io.Writer) error {
	filePath, err := config.GetDefaultFile()
	if err != nil {
		return err
	}

	cfg, err := config.Load(filePath)
	if err != nil {
		return err
	}

	added, err := cfg.AddEmail(email)
	if err != nil {
		return err
	}

	stored := config.NormalizeEmail(email)
	if added {
		err = config.Save(filePath, cfg)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Added email: %s\n", stored)
	} else {
		fmt.Fprintf(out, "Email already saved: %s\n", stored)
	}
	return nil
}

func RemoveEmail(email string, out io.Writer) error {
	filePath, err := config.GetDefaultFile()
	if err != nil {
		return err
	}

	cfg, err := config.Load(filePath)
	if err != nil {
		return err
	}

	target := config.NormalizeEmail(email)
	if !cfg.RemoveEmail(email) {
		return &config.FileError{
			Kind: NoSavedEmailMatches,
			Path: target,
		}
	}

	err = config.Save(filePath, cfg)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Removed email: %s\n", target)

	return nil
}

func GetConfiguredEmails() ([]string, error) {
	filePath, err := config.GetDefaultFile()
	if err != nil {
		return nil, err
	}

	cfg, err := config.Load(filePath)
	if err != nil {
		return nil, err
	}

	return cfg.Emails, nil
}
