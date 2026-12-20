package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/samarth-sangam/go-git-local-stats/internal/scan"
	"github.com/samarth-sangam/go-git-local-stats/internal/stat"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	var folder, email string
	var showVersion bool
	flag.StringVar(&folder, "add", "", "add a new folder to scan the git repositories")
	flag.StringVar(&email, "email", "your@example.com", "the email to scan")
	flag.BoolVar(&showVersion, "version", false, "print the version and exit")
	flag.Parse()

	if showVersion {
		fmt.Printf("go-git-local-stats %s (%s, %s)\n", version, commit, date)
		return
	}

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
