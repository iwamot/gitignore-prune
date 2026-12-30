package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"

	"github.com/iwamot/gitignore-prune/internal/git"
	"github.com/iwamot/gitignore-prune/internal/parse"
)

var version = devVersion

const helpText = `gitignore-prune — remove .gitignore entries that match nothing in the working tree.

Usage:
  gitignore-prune [<path>]    inspect .gitignore files in the repo containing <path> (default: cwd)
  gitignore-prune --fix       remove unmatched entries in place
  gitignore-prune -h, --help
  gitignore-prune -v, --version

Exit codes:
  0  no entries to prune, or --fix succeeded
  1  unmatched entries found (default mode only)
  2  usage error, or path is not inside a git repository
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	a, err := parseArgs(argv)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitUsage
	}
	info, _ := debug.ReadBuildInfo()
	if text := infoText(a, resolveVersion(version, info)); text != "" {
		fmt.Fprint(stdout, text)
		return exitOK
	}

	files, err := inspectRepo(a.path)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitUsage
	}
	if a.fix {
		if err := overwriteAll(replacements(files)); err != nil {
			fmt.Fprintln(stderr, err)
			return exitUsage
		}
	}
	fmt.Fprint(stdout, report(files, a.fix))
	return exitCode(files, a.fix)
}

// inspectRepo inspects every .gitignore of the repository containing path.
func inspectRepo(path string) ([]inspected, error) {
	repoRoot, err := git.RepoRoot(path)
	if err != nil {
		return nil, err
	}
	relPaths, err := git.ListGitignores(repoRoot)
	if err != nil {
		return nil, err
	}
	var files []inspected
	for _, relPath := range relPaths {
		file, found, err := inspectFile(repoRoot, relPath)
		if err != nil {
			return nil, err
		}
		if found {
			files = append(files, file)
		}
	}
	return files, nil
}

// inspectFile inspects the .gitignore at relPath. found is false when git reads
// none there.
func inspectFile(repoRoot, relPath string) (file inspected, found bool, err error) {
	absPath := filepath.Join(repoRoot, relPath)
	content, found, err := readGitignore(absPath)
	if err != nil || !found {
		return inspected{}, false, err
	}
	entries, err := inspectEntries(repoRoot, relPath, content)
	if err != nil {
		return inspected{}, false, err
	}
	return inspected{path: relPath, absPath: absPath, content: content, entries: entries}, true, nil
}

// readGitignore reads the .gitignore at path. found is false when git reads
// none there.
func readGitignore(path string) (content string, found bool, err error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", false, unlessMissing(err)
	}
	if !readByGit(info.Mode()) {
		return "", false, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false, err
	}
	return string(b), true, nil
}

// inspectEntries asks git about every entry in content, which is what the
// .gitignore at relPath holds.
func inspectEntries(repoRoot, relPath, content string) ([]entry, error) {
	var entries []entry
	for _, line := range parse.Entries(content) {
		prune, err := git.ShouldPrune(repoRoot, relPath, line.Text)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry{line: line, prune: prune})
	}
	return entries, nil
}

func overwriteAll(rs []replacement) error {
	for _, r := range rs {
		if err := overwrite(r.absPath, r.content); err != nil {
			return err
		}
	}
	return nil
}

// overwrite puts content, which is no longer than what the file holds, in the
// place of it. The file is cut to length after the write and not emptied
// before it, so that a full disk cannot leave it with nothing: writing over
// what is there needs no new space.
func overwrite(path, content string) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	// After the Close below this one does nothing, and after a failure the
	// failure is what there is to report.
	defer f.Close()
	if _, err := f.WriteString(content); err != nil {
		return err
	}
	if err := f.Truncate(int64(len(content))); err != nil {
		return err
	}
	return f.Close()
}
