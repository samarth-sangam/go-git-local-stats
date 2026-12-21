package scan

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var (
	DefaultIgnoreFiles = map[string]bool{
		"node_modules": true,
		"vendor":       true,
	}

	FileCannotBeCreated      = newFileErr("File cannot be created")
	FileCannotBeAccessed     = newFileErr("File cannot be accessed")
	FileCannotBeRead         = newFileErr("File cannot be read")
	FileCannotBeWritten      = newFileErr("File cannot be written")
	DirCannotBeAccessed      = newFileErr("Directory cannot be accessed")
	NoSavedRepositoryMatches = newFileErr("No saved repository matches")
)

const (
	fileChmod             = 0600
	newline               = "\n"
	gitDir                = ".git"
	defaultConfigFileName = ".go-git-local-stats"
)

type FileErr string

func (e *FileErr) Error() string {
	if e == nil {
		return ""
	}
	return string(*e)
}

func newFileErr(message string) *FileErr {
	err := FileErr(message)
	return &err
}

type FileError struct {
	Kind *FileErr
	Path string
	Err  error
}

func (err *FileError) Error() string {
	if err.Err == nil {
		return fmt.Sprintf("%s (%s)", err.Kind, err.Path)
	}
	return fmt.Sprintf("%s (%s): %v", err.Kind, err.Path, err.Err)
}

func (err *FileError) Unwrap() error {
	return err.Err
}

func (err *FileError) Is(target error) bool {
	targetKind, ok := target.(*FileErr)
	return ok &&
		targetKind != nil &&
		err.Kind != nil &&
		*targetKind == *err.Kind
}

func OpenFile(filePath string) (*os.File, error) {
	file, err := os.OpenFile(filePath, os.O_CREATE|os.O_APPEND|os.O_RDWR, fileChmod)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, &FileError{
				Kind: FileCannotBeCreated,
				Path: filePath,
				Err:  err,
			}

		} else {
			return nil, &FileError{
				Kind: FileCannotBeAccessed,
				Path: filePath,
				Err:  err,
			}
		}
	}

	return file, nil
}

func ParseFile(filePath string) ([]string, error) {
	file, err := OpenFile(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var lines []string
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		if line := strings.TrimSpace(scanner.Text()); line != "" {
			lines = append(lines, line)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, &FileError{
			Kind: FileCannotBeRead,
			Path: filePath,
			Err:  err,
		}
	}

	return lines, nil
}

func UpdateReposToFile(filePath string, repos []string) error {
	if err := os.WriteFile(filePath, []byte(strings.Join(repos, newline)), fileChmod); err != nil {
		return &FileError{
			Kind: FileCannotBeWritten,
			Path: filePath,
			Err:  err,
		}
	}

	return nil
}

func ignoreFolder(fileName string) bool {
	_, ok := DefaultIgnoreFiles[fileName]
	return ok
}

func GetRepositoriesRecursively(folder string, out io.Writer) ([]string, error) {
	folders := make([]string, 0)
	err := filepath.WalkDir(folder, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return &FileError{
				Kind: FileCannotBeAccessed,
				Path: path,
				Err:  err,
			}
		}

		if !d.IsDir() {
			return nil
		}

		if d.Name() == gitDir {
			repoPath := filepath.Dir(path)
			fmt.Fprintln(out, repoPath)
			folders = append(folders, repoPath)
			return filepath.SkipDir
		}

		if ignoreFolder(d.Name()) {
			return filepath.SkipDir
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return folders, nil
}

func GetDefaultFile() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", &FileError{
			Kind: DirCannotBeAccessed,
			Path: home,
			Err:  err,
		}
	}

	defaultFilePath := filepath.Join(home, defaultConfigFileName)

	return defaultFilePath, nil
}

func mergeRepos(newRepos, existingRepos []string) []string {
	seen := make(map[string]struct{}, len(existingRepos))
	for _, repo := range existingRepos {
		seen[repo] = struct{}{}
	}
	for _, i := range newRepos {
		if _, ok := seen[i]; !ok {
			existingRepos = append(existingRepos, i)
			seen[i] = struct{}{}
		}
	}

	return existingRepos
}

func AddRepositoriesToFile(file string, repositories []string) error {
	existingRepos, err := ParseFile(file)
	if err != nil {
		return err
	}

	repos := mergeRepos(repositories, existingRepos)
	err = UpdateReposToFile(file, repos)

	return err
}

func CacheFolder(folderName string, out io.Writer) error {
	absoluteFolderName, err := filepath.Abs(folderName)
	if err != nil {
		return &FileError{
			Kind: DirCannotBeAccessed,
			Path: folderName,
			Err:  err,
		}
	}

	fmt.Fprintf(out, "Found folders:\n\n")
	repositories, err := GetRepositoriesRecursively(absoluteFolderName, out)
	if err != nil {
		return err
	}
	defaultFile, err := GetDefaultFile()
	if err != nil {
		return err
	}
	err = AddRepositoriesToFile(defaultFile, repositories)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "\n\nSuccessfully added\n\n")
	return nil
}

func GetConfiguredRepos() ([]string, error) {
	file, err := GetDefaultFile()
	if err != nil {
		return nil, err
	}

	repos, err := ParseFile(file)
	if err != nil {
		return nil, err
	}

	return repos, nil
}

func matchesPath(repo, pathToRemove, absolutePath string, recursive bool) bool {
	if !filepath.IsAbs(repo) {
		return filepath.Clean(repo) == filepath.Clean(pathToRemove)
	}

	rel, err := filepath.Rel(absolutePath, repo)
	if err != nil {
		return false
	}

	if rel == "." {
		return true
	}

	return recursive && filepath.IsLocal(rel)
}

func splitRepos(currentRepos []string, pathToRemove, absolutePath string, recursive bool) (kept, removed []string) {
	for _, repo := range currentRepos {
		if matchesPath(repo, pathToRemove, absolutePath, recursive) {
			removed = append(removed, repo)
		} else {
			kept = append(kept, repo)
		}
	}
	return
}

func RemoveFolder(pathToRemove string, recursive bool, out io.Writer) error {
	absolutePathToRemove, err := filepath.Abs(pathToRemove)
	if err != nil {
		return &FileError{
			Kind: DirCannotBeAccessed,
			Path: pathToRemove,
			Err:  err,
		}
	}

	repos, err := GetConfiguredRepos()
	if err != nil {
		return err
	}

	kept, removed := splitRepos(repos, pathToRemove, absolutePathToRemove, recursive)
	if len(removed) == 0 {
		var hint error
		if !recursive {
			_, beneath := splitRepos(repos, pathToRemove, absolutePathToRemove, true)
			if len(beneath) > 0 {
				hint = fmt.Errorf("%d saved beneath it, use -remove-recursive to remove", len(beneath))
			}
		}
		return &FileError{
			Kind: NoSavedRepositoryMatches,
			Path: absolutePathToRemove,
			Err:  hint,
		}
	}

	file, err := GetDefaultFile()
	if err != nil {
		return err
	}

	if err := UpdateReposToFile(file, kept); err != nil {
		return err
	}

	fmt.Fprintf(out, "Removed repositories:\n\n")
	for _, repo := range removed {
		fmt.Fprintln(out, repo)
	}
	fmt.Fprintf(out, "\nSuccessfully removed %d\n", len(removed))

	return nil
}
