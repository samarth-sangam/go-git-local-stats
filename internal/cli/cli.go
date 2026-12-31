package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/samarth-sangam/go-git-local-stats/internal/color"
	"github.com/samarth-sangam/go-git-local-stats/internal/stat"
)

type Options struct {
	Folder          string
	Email           string
	ShowVersion     bool
	Back            int
	Remove          string
	RemoveRecursive string
	AddEmail        string
	RemoveEmail     string
	Days            int
	AllBranches     bool
	List            bool
	JSON            bool
	SVG             bool
	Color           string
	NoCache         bool
	ByWeekday       bool
	ByHour          bool
	ByRepo          bool
}

var (
	actionFlags = []string{"add", "remove", "remove-recursive", "add-email", "remove-email", "list"}
	notWithSVG  = []string{"json", "by-repo", "by-weekday", "by-hour", "color"}
)

func (o Options) Validate() error {
	if o.Back < 0 || o.Back > 20 {
		return fmt.Errorf("invalid -back value: must be between 0 and 20 (inclusive)")
	}

	if o.Days < 1 || o.Days > stat.MaxDays {
		return fmt.Errorf("invalid -days value: must be between 1 and 366 (inclusive)")
	}

	switch o.Color {
	case color.Auto, color.Always, color.Never:
	default:
		return fmt.Errorf("invalid -color value %q: must be auto, always or never", o.Color)
	}

	return nil
}

func passedFlags(flags *flag.FlagSet) []string {
	var passed []string
	flags.Visit(func(f *flag.Flag) {
		if getter, ok := f.Value.(flag.Getter); ok {
			if value := getter.Get(); value == false || value == "" {
				return
			}
		}
		passed = append(passed, f.Name)
	})
	return passed
}

func checkCombinations(passed []string, back int) error {
	var actions, reportOnly []string
	for _, name := range passed {
		switch {
		case slices.Contains(actionFlags, name):
			actions = append(actions, name)
		case name != "version":
			reportOnly = append(reportOnly, name)
		}
	}

	if len(actions) > 1 {
		return fmt.Errorf("use only one of %s", joinFlags(actionFlags))
	}

	if len(actions) == 1 && len(reportOnly) > 0 {
		return fmt.Errorf("%s cannot be used with -%s", joinFlags(reportOnly), actions[0])
	}

	if slices.Contains(passed, "svg") {
		var ignored []string
		for _, name := range passed {
			if slices.Contains(notWithSVG, name) {
				ignored = append(ignored, name)
			}
		}
		if len(ignored) > 0 {
			return fmt.Errorf("%s cannot be used with -svg", joinFlags(ignored))
		}
	}

	if back > 0 && slices.Contains(passed, "days") {
		return fmt.Errorf("-days cannot be used with -back")
	}

	return nil
}

func joinFlags(names []string) string {
	last := len(names) - 1
	if last == 0 {
		return "-" + names[0]
	}
	return "-" + strings.Join(names[:last], ", -") + " and -" + names[last]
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
	flags.StringVar(&opts.Email, "email", "", "the only author email to report on (default: your global Git user.email plus saved emails)")
	flags.BoolVar(&opts.ShowVersion, "version", false, "print the version and exit")
	flags.IntVar(&opts.Back, "back", 0, "go back this many 6-month periods, 0 to 20 (1 shows 12 to 6 months ago)")
	flags.StringVar(&opts.Remove, "remove", "", "remove the saved repository at this path (your repository files are not touched)")
	flags.StringVar(&opts.RemoveRecursive, "remove-recursive", "", "remove the saved repositories at and beneath this path (your repository files are not touched)")
	flags.StringVar(&opts.AddEmail, "add-email", "", "save an extra author email to count (case is ignored)")
	flags.StringVar(&opts.RemoveEmail, "remove-email", "", "remove a saved author email")
	flags.IntVar(&opts.Days, "days", stat.DefaultDays, "number of days to show, counting today (1 to 366); cannot be combined with -back")
	flags.BoolVar(&opts.AllBranches, "all-branches", false, "count commits on all local and remote-tracking branches, not just the checked-out one")
	flags.BoolVar(&opts.List, "list", false, "list the saved repositories and the author emails counted by default")
	flags.BoolVar(&opts.JSON, "json", false, "print the stats as JSON instead of a heatmap")
	flags.BoolVar(&opts.SVG, "svg", false, "print the heatmap as an SVG image, for example to save for a README")
	flags.StringVar(&opts.Color, "color", color.Auto, "color `mode`: auto, always or never (auto colors only a terminal and respects NO_COLOR)")
	flags.BoolVar(&opts.NoCache, "no-cache", false, "read every commit from Git, without reading or writing the commit cache")
	flags.BoolVar(&opts.ByWeekday, "by-weekday", false, "also show the number of commits on each day of the week")
	flags.BoolVar(&opts.ByHour, "by-hour", false, "also show the number of commits in each hour of the day")
	flags.BoolVar(&opts.ByRepo, "by-repo", false, "also show the number of commits in each repository")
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
	opts.AddEmail = strings.TrimSpace(opts.AddEmail)
	opts.RemoveEmail = strings.TrimSpace(opts.RemoveEmail)

	err := opts.Validate()
	if err == nil {
		err = checkCombinations(passedFlags(flags), opts.Back)
	}
	if err != nil {
		fmt.Fprintln(errOut, err)
		return Options{}, err
	}

	return opts, nil
}
