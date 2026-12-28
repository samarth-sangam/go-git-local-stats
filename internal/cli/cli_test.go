package cli

import (
	"bytes"
	"flag"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
	"github.com/samarth-sangam/go-git-local-stats/internal/color"
	"github.com/samarth-sangam/go-git-local-stats/internal/stat"
	"github.com/samarth-sangam/go-git-local-stats/internal/testenv"
)

func TestParseOptions(t *testing.T) {
	opts, err := ParseOptions([]string{"-email", "  you@example.com  ", "-add", " /projects "}, &bytes.Buffer{})
	assert.NoError(t, err)
	assert.Equal(t, opts.Email, "you@example.com")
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
	for _, args := range [][]string{{"-bogus"}, {"-add", "a", "b"}} {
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
	const withEmail = "-email cannot be used with -add-email, -remove-email or -list\n"
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-add", "a", "-remove", "b"}, multiple},
		{[]string{"-add", "a", "-remove-recursive", "b"}, multiple},
		{[]string{"-remove", "a", "-remove-recursive", "b"}, multiple},
		{[]string{"-add-email", "a@example.com", "-remove-email", "b@example.com"}, multiple},
		{[]string{"-email", "me@example.com", "-add-email", "a@example.com"}, withEmail},
		{[]string{"-email", "me@example.com", "-remove-email", "b@example.com"}, withEmail},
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

	opts, err = ParseOptions([]string{"-add-email", "me@example.com", "-back", "1"}, &bytes.Buffer{})
	assert.NoError(t, err, "-back is not an action")
	assert.Equal(t, opts.AddEmail, "me@example.com")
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

func TestOptionsValidateEmailActions(t *testing.T) {
	const multiple = "use only one of -add, -remove, -remove-recursive, -add-email, -remove-email and -list"
	const withEmail = "-email cannot be used with -add-email, -remove-email or -list"

	for _, c := range []struct {
		name string
		opts Options
		want string
	}{
		{"add-email alone", Options{AddEmail: "a@x.com"}, ""},
		{"remove-email alone", Options{RemoveEmail: "a@x.com"}, ""},
		{"email alone", Options{Email: "me@x.com"}, ""},
		{"email with add", Options{Email: "me@x.com", Folder: "/git"}, ""},
		{"add-email and remove-email", Options{AddEmail: "a@x.com", RemoveEmail: "b@x.com"}, multiple},
		{"add-email and add", Options{AddEmail: "a@x.com", Folder: "/git"}, multiple},
		{"email with add-email", Options{Email: "me@x.com", AddEmail: "a@x.com"}, withEmail},
		{"email with remove-email", Options{Email: "me@x.com", RemoveEmail: "a@x.com"}, withEmail},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.opts.Color = color.Auto
			c.opts.Days = stat.DefaultDays
			err := c.opts.Validate()
			if c.want == "" {
				assert.NoError(t, err)
				return
			}
			assert.Error(t, err)
			if err != nil {
				assert.Equal(t, err.Error(), c.want)
			}
		})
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
		{[]string{"-days", "184", "-back", "1"}, stat.DefaultDays},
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
		{"-list", "-email", "a@example.com"},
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

	for _, args := range [][]string{
		{"-json", "-list"},
		{"-json", "-add", "a"},
		{"-json", "-remove", "a"},
		{"-json", "-remove-recursive", "a"},
		{"-json", "-add-email", "a@example.com"},
		{"-json", "-remove-email", "a@example.com"},
	} {
		errOut := &bytes.Buffer{}
		_, err := ParseOptions(args, errOut)
		assert.Error(t, err, "%v", args)
		assert.Contains(t, errOut.String(), "-json cannot be used with", "%v", args)
	}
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
