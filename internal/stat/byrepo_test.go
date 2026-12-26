package stat

import (
	"bytes"
	"strings"
	"testing"

	"github.com/samarth-sangam/go-git-local-stats/internal/assert"
)

func TestRankRepos(t *testing.T) {
	for _, c := range []struct {
		name   string
		repos  []string
		counts []int
		want   []repoCount
	}{
		{"none", nil, nil, nil},
		{"all zero", []string{"a", "b"}, []int{0, 0}, nil},
		{"most commits first", []string{"a", "b", "c"}, []int{1, 12, 3}, []repoCount{{"b", 12}, {"c", 3}, {"a", 1}}},
		{"ties keep saved order", []string{"z", "m", "a"}, []int{2, 5, 2}, []repoCount{{"m", 5}, {"z", 2}, {"a", 2}}},
		{"zeros dropped", []string{"a", "b", "c"}, []int{0, 4, 0}, []repoCount{{"b", 4}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			assert.SliceEqual(t, rankRepos(c.repos, c.counts), c.want)
		})
	}
}

func TestPrintByRepo(t *testing.T) {
	for _, c := range []struct {
		name   string
		ranked []repoCount
		want   string
	}{
		{"none", nil, ""},
		{"aligned", []repoCount{{"/git/b", 120}, {"/git/a", 7}},
			"\nCommits by repository:\n\n120  /git/b\n  7  /git/a\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := &bytes.Buffer{}
			printByRepo(out, c.ranked)
			assert.Equal(t, out.String(), c.want)
		})
	}
}

func TestStatsByRepo(t *testing.T) {
	const target = "me@example.com"
	dirA, repoA := initRepo(t)
	dirB, repoB := initRepo(t)

	// The first commit is identical in both, so it is credited to dirA only.
	commitAs(t, repoA, target, fixedNow.AddDate(0, 0, -5))
	commitAs(t, repoB, target, fixedNow.AddDate(0, 0, -5))
	for daysAgo := 4; daysAgo > 1; daysAgo-- {
		commitAs(t, repoB, target, fixedNow.AddDate(0, 0, -daysAgo))
	}

	render := func(byRepo bool) string {
		out := &bytes.Buffer{}
		opts := Options{Days: DefaultDays, ByRepo: byRepo}
		Stats([]string{target}, []string{dirA, dirB}, fixedNow, opts, out)
		return out.String()
	}

	without := render(false)
	assert.Contains(t, without, "\n4 commits on 4 of 184 days\n")

	section, found := strings.CutPrefix(render(true), without)
	assert.True(t, found, "-by-repo must only add to the end of the output")
	assert.Equal(t, section, "\nCommits by repository:\n\n3  "+dirB+"\n1  "+dirA+"\n")
}
