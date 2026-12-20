package main

import (
	"flag"
	"log"
	"os"
	"time"

	"github.com/samarth-sangam/go-git-local-stats/scan"
	"github.com/samarth-sangam/go-git-local-stats/stat"
)

func main() {
	var folder, email string
	flag.StringVar(&folder, "add", "", "add a new folder to scan the git repositories")
	flag.StringVar(&email, "email", "your@example.com", "the email to scan")
	flag.Parse()

	if folder != "" {
		err := scan.CacheFolder(folder, os.Stdout)
		if err != nil {
			log.Fatal(err)
		}

		return
	}

	repos, err := scan.GetConfiguredRepos()
	if err != nil {
		log.Fatal(err)
	}

	stat.Stats(email, repos, time.Now(), os.Stdout)
}
