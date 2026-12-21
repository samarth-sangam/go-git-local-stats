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
	Folder          string
	Email           string
	ShowVersion     bool
	Back            int
	Remove          string
	RemoveRecursive string
}

func (o Options) Validate() error {
	if o.Back < 0 || o.Back > 20 {
		return fmt.Errorf("invalid -back value: must be between 0 and 20 (inclusive)")
	}

	actions := 0
	for _, path := range []string{o.Folder, o.Remove, o.RemoveRecursive} {
		if path != "" {
			actions++
		}
	}

	if actions > 1 {
		return fmt.Errorf("use only one of -add, -remove and -remove-recursive")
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
	flags.StringVar(&opts.Remove, "remove", "", "remove the saved repository at this path (nothing on disk is deleted)")
	flags.StringVar(&opts.RemoveRecursive, "remove-recursive", "", "remove the saved repositories at and beneath this path (nothing on disk is deleted)")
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

	paths := []struct {
		flag  string
		value *string
	}{
		{"-add", &opts.Folder},
		{"-remove", &opts.Remove},
		{"-remove-recursive", &opts.RemoveRecursive},
	}
	for _, p := range paths {
		expanded, err := expandHomePath(*p.value)
		if err != nil {
			err = fmt.Errorf("resolve %s path: %w", p.flag, err)
			fmt.Fprintln(errOut, err)
			return Options{}, err
		}
		*p.value = expanded
	}
	opts.Email = strings.TrimSpace(opts.Email)

	if err := opts.Validate(); err != nil {
		fmt.Fprintln(errOut, err)
		return Options{}, err
	}

	return opts, nil
}
