package scan

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"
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
	file, err := os.OpenFile(f.Name, os.O_APPEND|os.O_RDWR, 0755)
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

	if err := os.WriteFile(f.Name, []byte(strings.Join(contents, "\n")), 0755); err != nil {
		panic(err)
	}
}

func ignoreFolder(fileName string) bool {
	return fileName == "vendor" || fileName == "node_modules"
}

func findFoldersWithGit(folders []File, searchFolder File) []File {
	searchFolder.TrimSuffix("/")

	f, err := os.Open(searchFolder.Name)
	if err != nil {
		log.Fatal(err)
	}

	files, err := f.ReadDir(-1)
	if err != nil {
		log.Fatal(err)
	}

	path := NewFile(searchFolder.Name)

	for _, file := range files {
		if file.IsDir() {
			path.Name = searchFolder.Name + "/" + file.Name()
			if file.Name() == ".git" {
				path.TrimSuffix("/.git")
				fmt.Println(path)
				folders = append(folders, path)
				continue
			}

			if ignoreFolder(file.Name()) {
				continue
			}

			folders = findFoldersWithGit(folders, path)
		}
	}

	return folders
}

func GetRepositoriesRecursively(folder File) []File {
	return findFoldersWithGit(make([]File, 0), folder)
}

func GetDefaultFile() File {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}

	defaultFilePath := home + "/.go-git-local-stats"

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
