package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
	"github.com/samarth-sangam/go-git-local-stats/internal/color"
	"github.com/samarth-sangam/go-git-local-stats/internal/commitcache"
	"github.com/samarth-sangam/go-git-local-stats/internal/config"
	"github.com/samarth-sangam/go-git-local-stats/internal/gitconfig"
	"github.com/samarth-sangam/go-git-local-stats/internal/testenv"
)

// isolate gives the test its own home folder and global git config. It returns
// the path of the tool's config file inside that folder.
func isolate(t *testing.T, globalConfig string) string {
	t.Helper()
	home := t.TempDir()
	testenv.SetHome(t, home)

	gitConfig := filepath.Join(t.TempDir(), "gitconfig")
	assert.NoError(t, os.WriteFile(gitConfig, []byte(globalConfig), 0600))
	t.Setenv("GIT_CONFIG_GLOBAL", gitConfig)
	t.Chdir(t.TempDir())

	return filepath.Join(home, ".go-git-local-stats")
}

const globalEmailConfig = "[user]\n\temail = Global@Example.com\n"

func TestRunVersion(t *testing.T) {
	out := &bytes.Buffer{}
	errOut := &bytes.Buffer{}
	version = "1.2.3"
	t.Cleanup(func() { version = "dev" })
	code := run([]string{"-version"}, out, errOut)

	assert.Equal(t, code, 0)
	assert.Contains(t, out.String(), "go-git-local-stats 1.2.3")
	assert.Equal(t, errOut.String(), "")
}

func TestRunVersionWinsOverValidFlags(t *testing.T) {
	for _, args := range [][]string{
		{"-version", "-list"},
		{"-by-repo", "-days", "5", "-version"},
	} {
		out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
		assert.Equal(t, run(args, out, errOut), 0, "%v", args)
		assert.True(t, strings.HasPrefix(out.String(), "go-git-local-stats "), "%v", args)
		assert.Equal(t, errOut.String(), "", "%v", args)
	}
}

func TestRunRejectsIgnoredFlags(t *testing.T) {
	configFile := isolate(t, globalEmailConfig)

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-list", "-by-repo", "-days", "5"}, "-by-repo and -days cannot be used with -list\n"},
		{[]string{"-add-email", "a@x.com", "-no-cache"}, "-no-cache cannot be used with -add-email\n"},
	} {
		out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
		assert.Equal(t, run(c.args, out, errOut), 1, "%v", c.args)
		assert.Equal(t, out.String(), "", "%v", c.args)
		assert.Equal(t, errOut.String(), c.want, "%v", c.args)
	}

	_, err := os.Stat(configFile)
	assert.ErrorIs(t, err, os.ErrNotExist, "nothing was saved")
}

func TestRunReportsUnexpectedArguments(t *testing.T) {
	out := &bytes.Buffer{}
	errOut := &bytes.Buffer{}

	code := run([]string{"-add", "a", "b"}, out, errOut)

	assert.Equal(t, code, 1)
	assert.Contains(t, errOut.String(), "unexpected argument(s): b")
}

func TestRunRemove(t *testing.T) {
	home := t.TempDir()
	testenv.SetHome(t, home)
	work, api, other := testenv.Abs(t, "/git/work"), testenv.Abs(t, "/git/work/api"), testenv.Abs(t, "/git/other")
	saved := filepath.Join(home, ".go-git-local-stats")
	assert.NoError(t, os.WriteFile(saved, []byte(api+"\n"+other), 0600))

	out := &bytes.Buffer{}
	errOut := &bytes.Buffer{}

	code := run([]string{"-remove", work}, out, errOut)
	assert.Equal(t, code, 1)
	assert.Contains(t, errOut.String(), "No saved repository matches ("+work+"): 1 saved beneath it, use -remove-recursive to remove\n")

	code = run([]string{"-remove-recursive", work}, out, errOut)
	assert.Equal(t, code, 0)
	assert.Contains(t, out.String(), api)

	code = run([]string{"-remove", other}, out, errOut)
	assert.Equal(t, code, 0)
}

func TestAuthorEmails(t *testing.T) {
	for _, c := range []struct {
		name         string
		globalConfig string
		flag         string
		saved        []string
		want         []string
	}{
		{"flag wins over global and saved", globalEmailConfig, "me@x.com", []string{"a@x.com"}, []string{"me@x.com"}},
		{"flag skips an unreadable global config", "[user\n", "me@x.com", nil, []string{"me@x.com"}},
		{"global first, then saved", globalEmailConfig, "", []string{"a@x.com", "b@x.com"}, []string{"Global@Example.com", "a@x.com", "b@x.com"}},
		{"global only", globalEmailConfig, "", []string{}, []string{"Global@Example.com"}},
		{"no global, saved only", "", "", []string{"a@x.com"}, []string{"a@x.com"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			isolate(t, c.globalConfig)

			got, err := authorEmails(c.flag, c.saved)
			assert.NoError(t, err)
			assert.SliceEqual(t, got, c.want)
		})
	}

	t.Run("no global and nothing saved", func(t *testing.T) {
		isolate(t, "")

		_, err := authorEmails("", []string{})
		assert.ErrorIs(t, err, gitconfig.EmailNotConfigured)
		assert.Contains(t, err.Error(), "pass -email or save one with -add-email")
	})

	t.Run("invalid global config is reported even with saved emails", func(t *testing.T) {
		isolate(t, "[user\n")

		_, err := authorEmails("", []string{"a@x.com"})
		assert.Error(t, err)
		assert.NotErrorIs(t, err, gitconfig.EmailNotConfigured)
	})
}

func TestRunAddRemoveEmail(t *testing.T) {
	configFile := isolate(t, "")
	out, errOut := &bytes.Buffer{}, &bytes.Buffer{}

	assert.Equal(t, run([]string{"-add-email", " Me@X.com "}, out, errOut), 0)
	assert.Contains(t, out.String(), "Added email: me@x.com\n")

	out.Reset()
	assert.Equal(t, run([]string{"-add-email", "ME@x.com"}, out, errOut), 0)
	assert.Contains(t, out.String(), "Email already saved: me@x.com\n")

	cfg, err := config.Load(configFile)
	assert.NoError(t, err)
	assert.SliceEqual(t, cfg.Emails, []string{"me@x.com"})

	out.Reset()
	assert.Equal(t, run([]string{"-remove-email", "me@X.COM"}, out, errOut), 0)
	assert.Contains(t, out.String(), "Removed email: me@x.com\n")

	assert.Equal(t, run([]string{"-remove-email", "me@x.com"}, out, errOut), 1)
	assert.Contains(t, errOut.String(), "No saved email matches (me@x.com)")
}

func TestRunAddEmailErrors(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-add-email", "not-an-email"}, "is not an email address"},
		{[]string{"-email", "me@x.com", "-add-email", "a@x.com"}, "-email cannot be used with -add-email"},
	} {
		t.Run(strings.Join(c.args, " "), func(t *testing.T) {
			isolate(t, "")
			errOut := &bytes.Buffer{}

			assert.Equal(t, run(c.args, io.Discard, errOut), 1, "%v", c.args)
			assert.Contains(t, errOut.String(), c.want)
		})
	}
}

func TestRunUsesSavedEmailsWithoutGlobal(t *testing.T) {
	configFile := isolate(t, "")

	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	assert.NoError(t, err)
	wt, err := repo.Worktree()
	assert.NoError(t, err)
	sig := &object.Signature{Name: "me", Email: "Me@Work.com", When: time.Now()}
	_, err = wt.Commit("c", &git.CommitOptions{Author: sig, Committer: sig, AllowEmptyCommits: true})
	assert.NoError(t, err)

	assert.NoError(t, config.Save(configFile, config.Config{
		Repositories: []string{dir},
		Emails:       []string{"me@work.com"},
	}))

	out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
	assert.Equal(t, run([]string{"-color", "always"}, out, errOut), 0)
	assert.Equal(t, errOut.String(), "")
	// Today's cell (magenta) shows 1: matched despite the different case.
	assert.Contains(t, out.String(), "\033[1;37;45m  1 ")
}

func TestRunNeedsAnEmail(t *testing.T) {
	isolate(t, "")
	errOut := &bytes.Buffer{}

	assert.Equal(t, run(nil, io.Discard, errOut), 1)
	assert.Contains(t, errOut.String(), "pass -email or save one with -add-email")
}

func TestRunDays(t *testing.T) {
	isolate(t, globalEmailConfig)

	out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
	assert.Equal(t, run([]string{"-days", "30"}, out, errOut), 0)
	assert.Equal(t, errOut.String(), "")

	line, _, _ := strings.Cut(out.String(), "\n")
	from, to, found := strings.Cut(line, " to ")
	assert.True(t, found, "no date range in %q", line)

	start, err := time.Parse(time.DateOnly, from)
	assert.NoError(t, err)
	end, err := time.Parse(time.DateOnly, to)
	assert.NoError(t, err)
	assert.Equal(t, end.Sub(start), 29*24*time.Hour)
}

func TestRunAllBranches(t *testing.T) {
	configFile := isolate(t, globalEmailConfig)

	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	assert.NoError(t, err)
	wt, err := repo.Worktree()
	assert.NoError(t, err)
	sig := &object.Signature{Name: "me", Email: "global@example.com", When: time.Now()}
	opts := &git.CommitOptions{Author: sig, Committer: sig, AllowEmptyCommits: true}

	_, err = wt.Commit("base", opts)
	assert.NoError(t, err)
	base, err := repo.Head()
	assert.NoError(t, err)
	feature, err := wt.Commit("feature", opts)
	assert.NoError(t, err)

	// Leave "feature" only on its own branch, with HEAD back at "base".
	assert.NoError(t, repo.Storer.SetReference(base))
	assert.NoError(t, repo.Storer.SetReference(plumbing.NewHashReference("refs/heads/feature", feature)))
	assert.NoError(t, config.Save(configFile, config.Config{Repositories: []string{dir}}))

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-color", "always"}, "\033[1;37;45m  1 "},
		{[]string{"-all-branches", "-color", "always"}, "\033[1;37;45m  2 "},
	} {
		out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
		assert.Equal(t, run(c.args, out, errOut), 0, "%v", c.args)
		assert.Equal(t, errOut.String(), "", "%v", c.args)
		assert.Contains(t, out.String(), c.want, "%v", c.args)
	}
}

func TestRunList(t *testing.T) {
	for _, c := range []struct {
		name         string
		globalConfig string
		wantOut      string
		wantErr      string
	}{
		{"global email", globalEmailConfig, "Emails (1):\n\nGlobal@Example.com (global)\n", ""},
		{"no email", "", "No emails; save one with -add-email\n", ""},
		{"broken global config", "[user\n", "No emails; save one with -add-email\n", "could not read the global Git email"},
	} {
		t.Run(c.name, func(t *testing.T) {
			configFile := isolate(t, c.globalConfig)
			missing := filepath.Join(t.TempDir(), "gone")
			assert.NoError(t, config.Save(configFile, config.Config{Repositories: []string{missing}}))
			before, err := os.ReadFile(configFile)
			assert.NoError(t, err)

			out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
			assert.Equal(t, run([]string{"-list"}, out, errOut), 0)

			assert.Equal(t, out.String(), "Repositories (1):\n\n"+missing+" (missing)\n\n"+c.wantOut)
			if c.wantErr == "" {
				assert.Equal(t, errOut.String(), "")
			} else {
				assert.Contains(t, errOut.String(), c.wantErr)
			}

			after, err := os.ReadFile(configFile)
			assert.NoError(t, err)
			assert.Equal(t, string(after), string(before), "config unchanged")
		})
	}
}

func TestRunByRepo(t *testing.T) {
	configFile := isolate(t, globalEmailConfig)

	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	assert.NoError(t, err)
	wt, err := repo.Worktree()
	assert.NoError(t, err)
	sig := &object.Signature{Name: "me", Email: "global@example.com", When: time.Now()}
	_, err = wt.Commit("one", &git.CommitOptions{Author: sig, Committer: sig, AllowEmptyCommits: true})
	assert.NoError(t, err)
	assert.NoError(t, config.Save(configFile, config.Config{Repositories: []string{dir}}))

	for _, c := range []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"-by-repo"}, true},
	} {
		out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
		assert.Equal(t, run(c.args, out, errOut), 0, "%v", c.args)
		assert.Equal(t, errOut.String(), "", "%v", c.args)
		got := strings.HasSuffix(out.String(), "\nCommits by repository:\n\n1  "+dir+"\n")
		assert.Equal(t, got, c.want, "%v", c.args)
	}
}

func TestRunJSON(t *testing.T) {
	configFile := isolate(t, globalEmailConfig)

	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	logs := &bytes.Buffer{}
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))

	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	assert.NoError(t, err)
	wt, err := repo.Worktree()
	assert.NoError(t, err)
	sig := &object.Signature{Name: "me", Email: "global@example.com", When: time.Now()}
	_, err = wt.Commit("one", &git.CommitOptions{Author: sig, Committer: sig, AllowEmptyCommits: true})
	assert.NoError(t, err)

	missing := filepath.Join(t.TempDir(), "gone")
	assert.NoError(t, config.Save(configFile, config.Config{Repositories: []string{missing, dir}}))

	out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
	assert.Equal(t, run([]string{"-json"}, out, errOut), 0)
	assert.Equal(t, errOut.String(), "")
	assert.Contains(t, logs.String(), testenv.LogText(missing))

	var got struct {
		Summary struct{ Commits int }
	}
	assert.NoError(t, json.Unmarshal(out.Bytes(), &got), "stdout must be only JSON")
	assert.Equal(t, got.Summary.Commits, 1)
}

func TestRunColor(t *testing.T) {
	isolate(t, globalEmailConfig)

	for _, c := range []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"-color", "never"}, false},
		{[]string{"-color", "always"}, true},
		{[]string{"-json", "-color", "always"}, false},
	} {
		out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
		assert.Equal(t, run(c.args, out, errOut), 0, "%v", c.args)
		assert.Equal(t, errOut.String(), "", "%v", c.args)
		assert.Equal(t, strings.Contains(out.String(), "\033"), c.want, "%v", c.args)
	}
}

func cacheFiles(t *testing.T) []string {
	t.Helper()
	dir, err := commitcache.DefaultDir()
	assert.NoError(t, err)
	files, err := filepath.Glob(filepath.Join(dir, "*"))
	assert.NoError(t, err)
	return files
}

func TestRunCache(t *testing.T) {
	configFile := isolate(t, globalEmailConfig)

	var repos []string
	for range 2 {
		dir := t.TempDir()
		repo, err := git.PlainInit(dir, false)
		assert.NoError(t, err)
		wt, err := repo.Worktree()
		assert.NoError(t, err)
		sig := &object.Signature{Name: "me", Email: "global@example.com", When: time.Now()}
		_, err = wt.Commit("c", &git.CommitOptions{Author: sig, Committer: sig, AllowEmptyCommits: true})
		assert.NoError(t, err)
		repos = append(repos, dir)
	}
	assert.NoError(t, config.Save(configFile, config.Config{Repositories: repos}))

	assert.Equal(t, run([]string{"-no-cache"}, io.Discard, io.Discard), 0)
	assert.Equal(t, len(cacheFiles(t)), 0, "-no-cache writes nothing")

	assert.Equal(t, run(nil, io.Discard, io.Discard), 0)
	assert.Equal(t, len(cacheFiles(t)), 2)

	assert.NoError(t, os.RemoveAll(repos[0]))
	assert.Equal(t, run([]string{"-remove", repos[0]}, io.Discard, io.Discard), 0)

	dir, err := commitcache.DefaultDir()
	assert.NoError(t, err)
	left := cacheFiles(t)
	assert.RequireEqual(t, len(left), 1)
	assert.NoError(t, commitcache.Remove(dir, repos[1]))
	assert.Equal(t, len(cacheFiles(t)), 0, "the kept repository's file was left")
}

func TestRunCustomHeatmap(t *testing.T) {
	configFile := isolate(t, globalEmailConfig)
	heatmap := config.Heatmap{Today: "22"}
	assert.NoError(t, config.Save(configFile, config.Config{Heatmap: heatmap}))

	for mode, want := range map[string]bool{"always": true, "never": false} {
		out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
		assert.Equal(t, run([]string{"-color", mode}, out, errOut), 0, "%s", mode)
		assert.Equal(t, errOut.String(), "", "%s", mode)
		assert.Equal(t, strings.Contains(out.String(), "\033[1;37;48;5;22m"), want, "%s", mode)
	}

	assert.Equal(t, run([]string{"-add", t.TempDir()}, io.Discard, io.Discard), 0)
	cfg, err := config.Load(configFile)
	assert.NoError(t, err)
	assert.Equal(t, cfg.Heatmap.Today, heatmap.Today, "-add keeps the heatmap")
}

func TestRunByTime(t *testing.T) {
	configFile := isolate(t, globalEmailConfig)

	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	assert.NoError(t, err)
	wt, err := repo.Worktree()
	assert.NoError(t, err)
	sig := &object.Signature{Name: "me", Email: "global@example.com", When: time.Now()}
	_, err = wt.Commit("one", &git.CommitOptions{Author: sig, Committer: sig, AllowEmptyCommits: true})
	assert.NoError(t, err)
	assert.NoError(t, config.Save(configFile, config.Config{Repositories: []string{dir}}))

	for _, c := range []struct {
		args            []string
		weekdays, hours bool
	}{
		{nil, false, false},
		{[]string{"-by-weekday"}, true, false},
		{[]string{"-by-hour"}, false, true},
		{[]string{"-by-weekday", "-by-hour"}, true, true},
	} {
		out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
		assert.Equal(t, run(c.args, out, errOut), 0, "%v", c.args)
		assert.Equal(t, errOut.String(), "", "%v", c.args)
		assert.Equal(t, strings.Contains(out.String(), "\nCommits by weekday:\n"), c.weekdays, "%v", c.args)
		assert.Equal(t, strings.Contains(out.String(), "\nCommits by hour:\n"), c.hours, "%v", c.args)
	}
}

func TestRunSVG(t *testing.T) {
	configFile := isolate(t, globalEmailConfig)

	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })
	logs := &bytes.Buffer{}
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))

	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	assert.NoError(t, err)
	wt, err := repo.Worktree()
	assert.NoError(t, err)
	sig := &object.Signature{Name: "me", Email: "global@example.com", When: time.Now()}
	_, err = wt.Commit("one", &git.CommitOptions{Author: sig, Committer: sig, AllowEmptyCommits: true})
	assert.NoError(t, err)

	missing := filepath.Join(t.TempDir(), "gone")
	assert.NoError(t, config.Save(configFile, config.Config{
		Repositories: []string{missing, dir},
		Heatmap:      config.Heatmap{Levels: []color.Level{{From: 1, Color: "208"}}, Today: "22"},
	}))

	// A real file, as with "-svg > heatmap.svg", and NO_COLOR must not matter.
	t.Setenv("NO_COLOR", "1")
	path := filepath.Join(t.TempDir(), "heatmap.svg")
	file, err := os.Create(path)
	assert.NoError(t, err)
	errOut := &bytes.Buffer{}
	code := run([]string{"-svg"}, file, errOut)
	assert.NoError(t, file.Close())
	assert.Equal(t, code, 0)
	assert.Equal(t, errOut.String(), "")
	assert.Contains(t, logs.String(), testenv.LogText(missing))

	image, err := os.ReadFile(path)
	assert.NoError(t, err)
	var root struct{ XMLName xml.Name }
	assert.NoError(t, xml.Unmarshal(image, &root), "stdout must be only the image")
	assert.Equal(t, root.XMLName.Local, "svg")

	got := string(image)
	assert.Contains(t, got, `fill="#ff8700"`, "the configured color")
	assert.True(t, !strings.Contains(got, "#005f00"), "today is not highlighted")
	assert.True(t, !strings.Contains(got, "\033"), "no escape sequences")
}
