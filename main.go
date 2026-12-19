package main

import (
	"flag"

	"github.com/samarth-sangam/go-git-local-stats/scan"
	"github.com/samarth-sangam/go-git-local-stats/stat"
)

func main() {
	var folder, email string
	flag.StringVar(&folder, "add", "", "add a new folder to scan the git repositories")
	flag.StringVar(&email, "email", "your@example.com", "the email to scan")
	flag.Parse()

	if folder != "" {
		scan.CacheFolder(folder)
		return
	}

	stat.Stats(email)
}
