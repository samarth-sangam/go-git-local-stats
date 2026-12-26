package stat

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strconv"
)

type repoCount struct {
	path  string
	count int
}

func rankRepos(repos []string, counts []int) []repoCount {
	var ranked []repoCount
	for i, count := range counts {
		if count > 0 {
			ranked = append(ranked, repoCount{path: repos[i], count: count})
		}
	}

	slices.SortStableFunc(ranked, func(a, b repoCount) int {
		return cmp.Compare(b.count, a.count)
	})

	return ranked
}

func printByRepo(out io.Writer, ranked []repoCount) {
	if len(ranked) == 0 {
		return
	}

	fmt.Fprintf(out, "\nCommits by repository:\n\n")
	width := len(strconv.Itoa(ranked[0].count))
	for _, r := range ranked {
		fmt.Fprintf(out, "%*d  %s\n", width, r.count, r.path)
	}
}
