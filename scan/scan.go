package scan

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var (
	DefaultIgnoreFiles = map[string]bool{
		"node_modules": true,
		"vendor":       true,
	}
)

const (
	fileChmod             = 0600
	newline               = "\n"
	gitDir                = ".git"
	defaultConfigFileName = ".go-git-local-stats"
)

type File struct {
	Name string
}

func NewFile(folder string) File {
	return File{folder}
}

func (f *File) TrimSuffix(suffix string) {
	f.Name = strings.TrimSuffix(f.Name, suffix)
}

func (f *File) OpenFile() *os.File {
	file, err := os.OpenFile(f.Name, os.O_APPEND|os.O_RDWR, fileChmod)
	if err != nil {
		if os.IsNotExist(err) {
			file, err = os.Create(f.Name)
			if err != nil {
				panic(err)
			}
		} else {
			panic(err)
		}
	}

	return file
}

func (f *File) ParseFile() []File {
	file := f.OpenFile()
	defer file.Close()

	var lines []File
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		if line := strings.TrimSpace(scanner.Text()); line != "" {
			lines = append(lines, NewFile(line))
		}
	}

	if err := scanner.Err(); err != nil {
		panic(err)
	}

	return lines
}

func (f *File) UpdateReposToFile(repos []File) {
	contents := []string{}
	for _, repo := range repos {
		contents = append(contents, repo.Name)
	}

	if err := os.WriteFile(f.Name, []byte(strings.Join(contents, newline)), fileChmod); err != nil {
		panic(err)
	}
}

func ignoreFolder(fileName string) bool {
	_, ok := DefaultIgnoreFiles[fileName]
	return ok
}

func GetRepositoriesRecursively(folder File) []File {
	folders := make([]File, 0)
	err := filepath.WalkDir(folder.Name, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !d.IsDir() {
			return nil
		}

		if d.Name() == gitDir {
			repoPath := filepath.Dir(path)
			fmt.Println(repoPath)
			folders = append(folders, NewFile(repoPath))
			return filepath.SkipDir
		}

		if ignoreFolder(d.Name()) {
			return filepath.SkipDir
		}

		return nil
	})

	if err != nil {
		log.Fatal(err)
	}

	return folders
}

func GetDefaultFile() File {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}

	defaultFilePath := filepath.Join(home, defaultConfigFileName)

	return NewFile(defaultFilePath)
}

func presentInExisting(existingRepos []File, file File) bool {
	return slices.Contains(existingRepos, file)
}

func mergeRepos(newRepos, existingRepos []File) []File {
	for _, i := range newRepos {
		if !presentInExisting(existingRepos, i) {
			existingRepos = append(existingRepos, i)
		}
	}

	return existingRepos
}

func AddRepositoriesToFile(file File, repositories []File) {
	existingRepos := file.ParseFile()
	repos := mergeRepos(repositories, existingRepos)
	file.UpdateReposToFile(repos)
}

func CacheFolder(folderName string) {
	fmt.Printf("Found folders:\n\n")
	folder := NewFile(folderName)
	repositories := GetRepositoriesRecursively(folder)
	defaultFile := GetDefaultFile()
	AddRepositoriesToFile(defaultFile, repositories)
	fmt.Printf("\n\nSuccessfully added\n\n")
}
