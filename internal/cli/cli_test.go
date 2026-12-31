package cli

import (
	"bytes"
	"flag"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
	"github.com/samarth-sangam/go-git-local-stats/internal/color"
	"github.com/samarth-sangam/go-git-local-stats/internal/stat"
	"github.com/samarth-sangam/go-git-local-stats/internal/testenv"
)

func TestParseOptions(t *testing.T) {
	opts, err := ParseOptions([]string{"-email", "  you@example.com  "}, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.Equal(t, opts.Email, "you@example.com")

	opts, err = ParseOptions([]string{"-add", " /projects "}, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.Equal(t, opts.Folder, "/projects")
}

func TestExpandHomePath(t *testing.T) {
	home := t.TempDir()
	testenv.SetHome(t, home)

	got, err := expandHomePath("~/git")
	assert.NoError(t, err)
	assert.Equal(t, got, filepath.Join(home, "git"))
}

func TestParseOptionsPrintsErrorsOnce(t *testing.T) {
	for _, args := range [][]string{{"-bogus"}, {"-add", "a", "b"}, {"-list", "-by-repo"}} {
		errOut := &bytes.Buffer{}

		_, err := ParseOptions(args, errOut)

		assert.Error(t, err, "%v", args)
		if err != nil {
			assert.Equal(t, strings.Count(errOut.String(), err.Error()), 1, "%v", args)
		}
	}
}

func TestParseOptionsValidatesBack(t *testing.T) {
	for _, args := range [][]string{{"-back", "-1"}, {"-back", "21"}} {
		errOut := &bytes.Buffer{}

		_, err := ParseOptions(args, errOut)

		assert.Error(t, err, "%v", args)
		assert.Equal(t, errOut.String(), "invalid -back value: must be between 0 and 20 (inclusive)\n")
	}
}

func TestOptionsValidateBackBoundaries(t *testing.T) {
	for _, back := range []int{-1, 21} {
		err := (Options{Back: back, Days: stat.DefaultDays, Color: color.Auto}).Validate()
		assert.Error(t, err, "back %d", back)
		if err != nil {
			assert.Equal(t, err.Error(), "invalid -back value: must be between 0 and 20 (inclusive)")
		}
	}

	for _, back := range []int{0, 20} {
		err := (Options{Back: back, Days: stat.DefaultDays, Color: color.Auto}).Validate()
		assert.NoError(t, err, "back %d", back)
	}
}

func TestParseOptionsBack(t *testing.T) {
	opts, err := ParseOptions(nil, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.Equal(t, opts.Back, 0)

	opts, err = ParseOptions([]string{"-back", "2"}, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.Equal(t, opts.Back, 2)
}

func TestParseOptionsRemove(t *testing.T) {
	home := t.TempDir()
	testenv.SetHome(t, home)

	opts, err := ParseOptions([]string{"-remove", "~/git"}, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.Equal(t, opts.Remove, filepath.Join(home, "git"))

	opts, err = ParseOptions([]string{"-remove-recursive", "~/git"}, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.Equal(t, opts.RemoveRecursive, filepath.Join(home, "git"))

	opts, err = ParseOptions([]string{"-add-email", "a@example.com"}, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.Equal(t, opts.AddEmail, "a@example.com")

	opts, err = ParseOptions([]string{"-remove-email", "b@example.com"}, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.Equal(t, opts.RemoveEmail, "b@example.com")
}

func TestParseOptionsRejectsMultipleActions(t *testing.T) {
	const multiple = "use only one of -add, -remove, -remove-recursive, -add-email, -remove-email and -list\n"
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-add", "a", "-remove", "b"}, multiple},
		{[]string{"-add", "a", "-remove-recursive", "b"}, multiple},
		{[]string{"-remove", "a", "-remove-recursive", "b"}, multiple},
		{[]string{"-add-email", "a@example.com", "-remove-email", "b@example.com"}, multiple},
		{[]string{"-add", "a", "-add-email", "a@example.com"}, multiple},
		{[]string{"-remove", "a", "-add-email", "a@example.com"}, multiple},
		{[]string{"-remove-recursive", "a", "-remove-email", "b@example.com"}, multiple},
		{[]string{"-add", "a", "-remove-email", "b@example.com"}, multiple},
		{[]string{"-add", "a", "-remove", "b", "-add-email", "c@example.com"}, multiple},
		{[]string{"-email", "me@example.com", "-add-email", "a@example.com", "-remove-email", "b@example.com"}, multiple},
	} {
		errOut := &bytes.Buffer{}

		_, err := ParseOptions(c.args, errOut)

		assert.Error(t, err, "%v", c.args)
		assert.Equal(t, errOut.String(), c.want)
	}
}

func TestParseOptionsEmailActions(t *testing.T) {
	opts, err := ParseOptions([]string{"-add-email", "  Me@Example.com  "}, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.Equal(t, opts.AddEmail, "Me@Example.com", "trimmed, case kept")

	opts, err = ParseOptions([]string{"-remove-email", " Me@Example.com "}, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.Equal(t, opts.RemoveEmail, "Me@Example.com", "trimmed, case kept")
}

func TestParseOptionsBlankEmailActionIsNoAction(t *testing.T) {
	for _, args := range [][]string{
		{"-add-email", ""},
		{"-add-email", "   "},
		{"-remove-email", "   "},
		{"-email", "me@example.com", "-add-email", "  "},
	} {
		opts, err := ParseOptions(args, &bytes.Buffer{})
		assert.NoError(t, err, "%v", args)
		assert.Equal(t, opts.AddEmail, "", "%v", args)
		assert.Equal(t, opts.RemoveEmail, "", "%v", args)
	}
}

func TestParseOptionsRejectsReportFlagsWithActions(t *testing.T) {
	actions := [][]string{
		{"-add", "a"},
		{"-remove", "a"},
		{"-remove-recursive", "a"},
		{"-add-email", "a@example.com"},
		{"-remove-email", "a@example.com"},
		{"-list"},
	}
	reportFlags := [][]string{
		{"-email", "me@example.com"},
		{"-email", "false"},
		{"-back", "1"},
		{"-back", "0"},
		{"-days", "5"},
		{"-days", "184"},
		{"-all-branches"},
		{"-json"},
		{"-svg"},
		{"-color", "never"},
		{"-color", "auto"},
		{"-no-cache"},
		{"-by-weekday"},
		{"-by-hour"},
		{"-by-repo"},
	}

	for _, action := range actions {
		_, err := ParseOptions(action, &bytes.Buffer{})
		assert.NoError(t, err, "%v", action)

		for _, report := range reportFlags {
			want := fmt.Sprintf("%s cannot be used with %s\n", report[0], action[0])
			for _, args := range [][]string{slices.Concat(action, report), slices.Concat(report, action)} {
				t.Run(strings.Join(args, " "), func(t *testing.T) {
					errOut := &bytes.Buffer{}
					_, err := ParseOptions(args, errOut)
					assert.Error(t, err)
					assert.Equal(t, errOut.String(), want)
				})
			}
		}
	}
}

func TestParseOptionsNamesEveryIgnoredFlag(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-list", "-by-repo", "-days", "5"}, "-by-repo and -days cannot be used with -list\n"},
		{[]string{"-list", "-json", "-days", "5", "-by-hour"}, "-by-hour, -days and -json cannot be used with -list\n"},
		{[]string{"-list", "-back", "1", "-days", "5"}, "-back and -days cannot be used with -list\n"},
		{[]string{"-list", "-by-repo=false", "-json"}, "-json cannot be used with -list\n"},
		{[]string{"-list", "-version", "-json"}, "-json cannot be used with -list\n"},
	} {
		errOut := &bytes.Buffer{}
		_, err := ParseOptions(c.args, errOut)
		assert.Error(t, err, "%v", c.args)
		assert.Equal(t, errOut.String(), c.want, "%v", c.args)
	}
}

func TestParseOptionsAllowsHarmlessFlags(t *testing.T) {
	for _, args := range [][]string{
		{"-list", "-by-repo=false", "-by-hour=false", "-by-weekday=false"},
		{"-list", "-json=false", "-all-branches=false", "-no-cache=false"},
		{"-list", "-by-repo", "-by-repo=false"},
		{"-list", "-email", ""},
		{"-list", "-email", "   "},
		{"-list", "-add", " ", "-remove-email", ""},
		{"-list=false", "-by-repo"},
		{"-add", "", "-by-repo"},
		{"-remove", " ", "-days", "5"},
		{"-remove-recursive", "", "-json"},
		{"-version", "-list"},
		{"-version", "-by-repo", "-days", "5"},
		{"-back", "0", "-days", "5"},
	} {
		errOut := &bytes.Buffer{}
		_, err := ParseOptions(args, errOut)
		assert.NoError(t, err, "%v", args)
		assert.Equal(t, errOut.String(), "", "%v", args)
	}
}

func TestParseOptionsReportFlagsCombine(t *testing.T) {
	common := []string{
		"-email", "me@example.com", "-all-branches", "-json", "-color", "always",
		"-no-cache", "-by-weekday", "-by-hour", "-by-repo",
	}
	for _, period := range [][]string{{"-days", "5"}, {"-back", "1"}} {
		args := slices.Concat(common, period)
		_, err := ParseOptions(args, &bytes.Buffer{})
		assert.NoError(t, err, "%v", args)
	}
}

func TestParseOptionsHelpListsEmailFlags(t *testing.T) {
	errOut := &bytes.Buffer{}
	_, err := ParseOptions([]string{"-h"}, errOut)
	assert.ErrorIs(t, err, flag.ErrHelp)
	assert.Contains(t, errOut.String(), "-add-email")
	assert.Contains(t, errOut.String(), "-remove-email")
}

func TestParseOptionsDays(t *testing.T) {
	for _, c := range []struct {
		args []string
		want int
	}{
		{nil, stat.DefaultDays},
		{[]string{"-days", "1"}, 1},
		{[]string{"-days", "30"}, 30},
		{[]string{"-days", "366"}, stat.MaxDays},
		{[]string{"-days", "184"}, stat.DefaultDays},
	} {
		opts, err := ParseOptions(c.args, &bytes.Buffer{})
		assert.NoError(t, err, "%v", c.args)
		assert.Equal(t, opts.Days, c.want, "%v", c.args)
	}
}

func TestParseOptionsRejectsInvalidDays(t *testing.T) {
	const outOfRange = "invalid -days value: must be between 1 and 366 (inclusive)\n"
	const withBack = "-days cannot be used with -back\n"

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-days", "-1"}, outOfRange},
		{[]string{"-days", "0"}, outOfRange},
		{[]string{"-days", "367"}, outOfRange},
		{[]string{"-days", "30", "-back", "1"}, withBack},
		{[]string{"-back", "1", "-days", "184"}, withBack},
	} {
		errOut := &bytes.Buffer{}
		_, err := ParseOptions(c.args, errOut)
		assert.Error(t, err, "%v", c.args)
		assert.Equal(t, errOut.String(), c.want, "%v", c.args)
	}
}

func TestParseOptionsAllBranches(t *testing.T) {
	for _, c := range []struct {
		args     []string
		want     bool
		wantBack int
	}{
		{nil, false, 0},
		{[]string{"-all-branches"}, true, 0},
		{[]string{"-all-branches", "-back", "1"}, true, 1},
	} {
		opts, err := ParseOptions(c.args, &bytes.Buffer{})
		assert.NoError(t, err, "%v", c.args)
		assert.Equal(t, opts.AllBranches, c.want, "%v", c.args)
		assert.Equal(t, opts.Back, c.wantBack, "%v", c.args)
	}
}

func TestParseOptionsList(t *testing.T) {
	opts, err := ParseOptions([]string{"-list"}, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.True(t, opts.List)

	for _, args := range [][]string{
		{"-list", "-add", "a"},
		{"-list", "-remove", "a"},
		{"-list", "-remove-recursive", "a"},
		{"-list", "-add-email", "a@example.com"},
		{"-list", "-remove-email", "a@example.com"},
	} {
		errOut := &bytes.Buffer{}
		_, err := ParseOptions(args, errOut)
		assert.Error(t, err, "%v", args)
		assert.Contains(t, errOut.String(), "-list", "%v", args)
	}
}

func TestParseOptionsByRepo(t *testing.T) {
	for _, c := range []struct {
		args     []string
		want     bool
		wantBack int
	}{
		{nil, false, 0},
		{[]string{"-by-repo"}, true, 0},
		{[]string{"-by-repo", "-back", "1"}, true, 1},
	} {
		opts, err := ParseOptions(c.args, &bytes.Buffer{})
		assert.NoError(t, err, "%v", c.args)
		assert.Equal(t, opts.ByRepo, c.want, "%v", c.args)
		assert.Equal(t, opts.Back, c.wantBack, "%v", c.args)
	}
}

func TestParseOptionsJSON(t *testing.T) {
	opts, err := ParseOptions([]string{"-json", "-by-repo", "-all-branches", "-days", "30", "-email", "a@example.com"}, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.True(t, opts.JSON)
}

func TestParseOptionsColor(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, color.Auto},
		{[]string{"-color", "auto"}, color.Auto},
		{[]string{"-color", "always"}, color.Always},
		{[]string{"-color=never"}, color.Never},
	} {
		opts, err := ParseOptions(c.args, &bytes.Buffer{})
		assert.NoError(t, err, "%v", c.args)
		assert.Equal(t, opts.Color, c.want, "%v", c.args)
	}

	for _, value := range []string{"", "sometimes", "Always"} {
		errOut := &bytes.Buffer{}
		_, err := ParseOptions([]string{"-color", value}, errOut)
		assert.Error(t, err, "%q", value)
		assert.Equal(t, errOut.String(), fmt.Sprintf("invalid -color value %q: must be auto, always or never\n", value))
	}
}

func TestParseOptionsByWeekday(t *testing.T) {
	for _, c := range []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"-by-weekday"}, true},
		{[]string{"-by-weekday", "-by-repo", "-json", "-back", "1"}, true},
	} {
		opts, err := ParseOptions(c.args, &bytes.Buffer{})
		assert.NoError(t, err, "%v", c.args)
		assert.Equal(t, opts.ByWeekday, c.want, "%v", c.args)
	}
}

func TestParseOptionsByHour(t *testing.T) {
	for _, c := range []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"-by-hour"}, true},
		{[]string{"-by-hour", "-by-weekday", "-by-repo", "-json", "-back", "1"}, true},
	} {
		opts, err := ParseOptions(c.args, &bytes.Buffer{})
		assert.NoError(t, err, "%v", c.args)
		assert.Equal(t, opts.ByHour, c.want, "%v", c.args)
	}
}

func TestParseOptionsSVG(t *testing.T) {
	for _, c := range []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"-svg"}, true},
		{[]string{"-svg", "-days", "30", "-email", "me@example.com", "-all-branches", "-no-cache"}, true},
		{[]string{"-svg", "-back", "1"}, true},
		{[]string{"-svg", "-json=false", "-by-repo=false", "-by-weekday=false", "-by-hour=false"}, true},
		{[]string{"-svg=false", "-json", "-by-repo", "-color", "always"}, false},
	} {
		errOut := &bytes.Buffer{}
		opts, err := ParseOptions(c.args, errOut)
		assert.NoError(t, err, "%v", c.args)
		assert.Equal(t, opts.SVG, c.want, "%v", c.args)
		assert.Equal(t, errOut.String(), "", "%v", c.args)
	}
}

func TestParseOptionsSVGRejectsIgnoredFlags(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-svg", "-json"}, "-json cannot be used with -svg\n"},
		{[]string{"-by-repo", "-svg"}, "-by-repo cannot be used with -svg\n"},
		{[]string{"-svg", "-by-weekday"}, "-by-weekday cannot be used with -svg\n"},
		{[]string{"-svg", "-by-hour"}, "-by-hour cannot be used with -svg\n"},
		{[]string{"-svg", "-color", "always"}, "-color cannot be used with -svg\n"},
		{[]string{"-svg", "-color", "auto"}, "-color cannot be used with -svg\n"},
		{[]string{"-svg", "-json", "-days", "5", "-by-repo"}, "-by-repo and -json cannot be used with -svg\n"},
		{[]string{"-svg", "-days", "5", "-back", "1"}, "-days cannot be used with -back\n"},
	} {
		errOut := &bytes.Buffer{}
		_, err := ParseOptions(c.args, errOut)
		assert.Error(t, err, "%v", c.args)
		assert.Equal(t, errOut.String(), c.want, "%v", c.args)
	}
}
