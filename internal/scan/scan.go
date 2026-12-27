package scan

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/samarth-sangam/go-git-local-stats/internal/commitcache"
	"github.com/samarth-sangam/go-git-local-stats/internal/config"
	"github.com/samarth-sangam/go-git-local-stats/internal/gitrepo"
)

const (
	gitDir   = ".git"
	headFile = "HEAD"
)

var (
	NoSavedRepositoryMatches = config.NewFileErr("No saved repository matches")
)

func checkRepository(path string) error {
	repo, err := gitrepo.Open(path)
	if err != nil {
		return err
	}
	return repo.Close()
}

func isBareRepository(path string) (bool, error) {
	for _, name := range []string{"objects", "refs"} {
		info, err := os.Stat(filepath.Join(path, name))
		if err != nil || !info.IsDir() {
			return false, nil
		}
	}

	repo, err := gitrepo.Open(path)
	if err != nil {
		return false, err
	}
	defer repo.Close()

	cfg, err := repo.Config()
	if err != nil {
		return false, err
	}

	return cfg.Core.IsBare, nil
}

func GetRepositoriesRecursively(folder string, foldersToExclude []string, out io.Writer) ([]string, error) {
	foldersToExcludeMap := make(map[string]struct{}, len(foldersToExclude))
	for _, f := range foldersToExclude {
		foldersToExcludeMap[f] = struct{}{}
	}

	// WalkDir does not follow a symlinked root. A trailing separator makes it
	// do so while keeping the path the user typed, which -remove matches on.
	root := folder
	if info, err := os.Lstat(folder); err == nil && info.Mode()&os.ModeSymlink != 0 {
		root += string(filepath.Separator)
	}
	folders := make([]string, 0)
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if path != root {
				slog.Warn("Skipping folder "+path, "error", err)
				return filepath.SkipDir
			}
			return &config.FileError{
				Kind: config.FileCannotBeAccessed,
				Path: path,
				Err:  err,
			}
		}

		if d.Name() == gitDir {
			repoPath := filepath.Dir(path)
			if !d.IsDir() {
				if err := checkRepository(repoPath); err != nil {
					slog.Warn("Skipping repository "+repoPath, "error", err)
					return nil
				}
			}

			fmt.Fprintln(out, repoPath)
			folders = append(folders, repoPath)
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if !d.IsDir() {
			if d.Name() != headFile {
				return nil
			}

			repoPath := filepath.Dir(path)
			bare, err := isBareRepository(repoPath)
			if err != nil {
				slog.Warn("Skipping repository "+repoPath, "error", err)
				return nil
			}
			if bare {
				fmt.Fprintln(out, repoPath)
				folders = append(folders, repoPath)
			}

			return nil
		}

		if path == root {
			return nil
		}

		if _, ok := foldersToExcludeMap[d.Name()]; ok {
			return filepath.SkipDir
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return folders, nil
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

func CacheFolder(folderName string, out io.Writer) error {
	absoluteFolderName, err := filepath.Abs(folderName)
	if err != nil {
		return &config.FileError{
			Kind: config.DirCannotBeAccessed,
			Path: folderName,
			Err:  err,
		}
	}

	defaultFile, err := config.GetDefaultFile()
	if err != nil {
		return err
	}
	cfg, err := config.Load(defaultFile)
	if err != nil {
		return err
	}

	fmt.Fprintf(out, "Found folders:\n\n")
	repositories, err := GetRepositoriesRecursively(absoluteFolderName, cfg.Exclude, out)
	if err != nil {
		return err
	}

	before := len(cfg.Repositories)
	cfg.Repositories = mergeRepos(repositories, cfg.Repositories)
	added := len(cfg.Repositories) - before
	if err := config.Save(defaultFile, cfg); err != nil {
		return err
	}

	switch {
	case len(repositories) == 0:
		fmt.Fprintln(out, "No repositories found")
	case added == 0:
		fmt.Fprintf(out, "\nNothing new to add (%d already saved)\n", len(repositories))
	default:
		fmt.Fprintf(out, "\nSuccessfully added %d (%d already saved)\n", added, len(repositories)-added)
	}
	return nil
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

func RemoveFolder(pathToRemove string, recursive bool, cacheDir string, out io.Writer) error {
	absolutePathToRemove, err := filepath.Abs(pathToRemove)
	if err != nil {
		return &config.FileError{
			Kind: config.DirCannotBeAccessed,
			Path: pathToRemove,
			Err:  err,
		}
	}

	file, err := config.GetDefaultFile()
	if err != nil {
		return err
	}
	cfg, err := config.Load(file)
	if err != nil {
		return err
	}
	repos := cfg.Repositories

	kept, removed := splitRepos(repos, pathToRemove, absolutePathToRemove, recursive)
	if len(removed) == 0 {
		var hint error
		if !recursive {
			_, beneath := splitRepos(repos, pathToRemove, absolutePathToRemove, true)
			if len(beneath) > 0 {
				hint = fmt.Errorf("%d saved beneath it, use -remove-recursive to remove", len(beneath))
			}
		}
		return &config.FileError{
			Kind: NoSavedRepositoryMatches,
			Path: absolutePathToRemove,
			Err:  hint,
		}
	}

	cfg.Repositories = kept
	if err := config.Save(file, cfg); err != nil {
		return err
	}

	for _, repo := range removed {
		if err := commitcache.Remove(cacheDir, repo); err != nil {
			slog.Warn("Could not remove the commit cache for "+repo, "error", err)
		}
	}

	fmt.Fprintf(out, "Removed repositories:\n\n")
	for _, repo := range removed {
		fmt.Fprintln(out, repo)
	}
	fmt.Fprintf(out, "\nSuccessfully removed %d\n", len(removed))

	return nil
}
