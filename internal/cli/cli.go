package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Options struct {
	Folder      string
	Email       string
	ShowVersion bool
	Back        int
}

func (o Options) Validate() error {
	if o.Back < 0 || o.Back > 20 {
		return fmt.Errorf("invalid -back value: must be between 0 and 20 (inclusive)")
	}

	return nil
}

func expandHomePath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "~" {
		return os.UserHomeDir()
	}
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, strings.TrimPrefix(path, "~/")), nil
	}
	return path, nil
}

// ParseOptions parses args. Any error has already been printed to errOut.
func ParseOptions(args []string, errOut io.Writer) (Options, error) {
	var opts Options
	flags := flag.NewFlagSet("go-git-local-stats", flag.ContinueOnError)
	flags.SetOutput(errOut)
	flags.StringVar(&opts.Folder, "add", "", "add a new folder to scan the git repositories")
	flags.StringVar(&opts.Email, "email", "", "the author email to report on (default: your global Git user.email)")
	flags.BoolVar(&opts.ShowVersion, "version", false, "print the version and exit")
	flags.IntVar(&opts.Back, "back", 0, "go back this many 6-month periods, 0 to 20 (1 shows 12 to 6 months ago)")
	flags.Usage = func() {
		fmt.Fprintf(errOut, "Usage: go-git-local-stats [options]\n\n")
		flags.PrintDefaults()
	}

	if err := flags.Parse(args); err != nil {
		return Options{}, err
	}

	if flags.NArg() != 0 {
		err := fmt.Errorf("unexpected argument(s): %s", strings.Join(flags.Args(), " "))
		fmt.Fprintln(errOut, err)
		return Options{}, err
	}

	if err := opts.Validate(); err != nil {
		fmt.Fprintln(errOut, err)
		return Options{}, err
	}

	folder, err := expandHomePath(opts.Folder)
	if err != nil {
		err = fmt.Errorf("resolve -add folder: %w", err)
		fmt.Fprintln(errOut, err)
		return Options{}, err
	}
	opts.Folder = folder
	opts.Email = strings.TrimSpace(opts.Email)
	return opts, nil
}
