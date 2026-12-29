package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/iwamot/gitignore-prune/internal/format"
	"github.com/iwamot/gitignore-prune/internal/git"
	"github.com/iwamot/gitignore-prune/internal/parse"
	"github.com/iwamot/gitignore-prune/internal/rewrite"
)

const (
	exitOK          = 0
	exitPrunesFound = 1
	exitUsage       = 2
)

const devVersion = "0.0.0-dev"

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

type cliArgs struct {
	showHelp    bool
	showVersion bool
	fix         bool
	path        string
}

func parseArgs(argv []string) (cliArgs, error) {
	a := cliArgs{path: "."}
	pathSet := false
	for _, arg := range argv {
		switch arg {
		case "-h", "--help":
			a.showHelp = true
		case "-v", "--version":
			a.showVersion = true
		case "--fix":
			a.fix = true
		default:
			if len(arg) > 0 && arg[0] == '-' {
				return cliArgs{}, fmt.Errorf("unknown flag: %s", arg)
			}
			if pathSet {
				return cliArgs{}, fmt.Errorf("multiple paths given")
			}
			a.path = arg
			pathSet = true
		}
	}
	return a, nil
}

// resolveVersion picks the most authoritative version string available.
//
// Priority:
//  1. injected (set via `-ldflags '-X main.version=...'` during a GoReleaser
//     build) when it differs from devVersion.
//  2. info.Main.Version when present and not "(devel)" or "" — this is what
//     `go install module@vX.Y.Z` records, even though ldflags don't apply.
//     Its leading "v" is dropped, so every way of installing prints the
//     version as GoReleaser and the Homebrew cask spell it.
//  3. injected (devVersion) as the final fallback.
func resolveVersion(injected string, info *debug.BuildInfo) string {
	if injected != devVersion {
		return injected
	}
	if info != nil {
		v := info.Main.Version
		if v != "" && v != "(devel)" {
			return strings.TrimPrefix(v, "v")
		}
	}
	return injected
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
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return err
	}
	if err := f.Truncate(int64(len(content))); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	a, err := parseArgs(argv)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitUsage
	}
	if a.showHelp {
		fmt.Fprint(stdout, helpText)
		return exitOK
	}
	if a.showVersion {
		info, _ := debug.ReadBuildInfo()
		fmt.Fprintln(stdout, resolveVersion(version, info))
		return exitOK
	}

	repoRoot, err := git.RepoRoot(a.path)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitUsage
	}

	paths, err := git.ListGitignores(repoRoot)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitUsage
	}

	type fileWork struct {
		absPath string
		content string
		drop    map[int]bool
	}
	var fileResults []format.FileResult
	var works []fileWork
	pruneCount := 0

	for _, relPath := range paths {
		absPath := filepath.Join(repoRoot, relPath)
		info, err := os.Lstat(absPath)
		if errors.Is(err, fs.ErrNotExist) {
			// Deleted but still tracked, or left out by a sparse checkout.
			continue
		}
		if err != nil {
			fmt.Fprintln(stderr, err)
			return exitUsage
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			// Git does not follow a .gitignore that is a symbolic link, so
			// its entries ignore nothing here, and the file it leads to may
			// belong to something outside the repository.
			continue
		}
		contentBytes, err := os.ReadFile(absPath)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return exitUsage
		}
		content := string(contentBytes)

		var entries []format.Entry
		drop := map[int]bool{}
		for _, ln := range parse.Parse(content) {
			if ln.Kind != parse.KindEntry {
				continue
			}
			shouldPrune, err := git.ShouldPrune(repoRoot, relPath, ln.Text)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return exitUsage
			}
			status := format.Keep
			if shouldPrune {
				status = format.Prune
				drop[ln.LineNo] = true
				pruneCount++
			}
			entries = append(entries, format.Entry{Status: status, Text: ln.Text})
		}

		fileResults = append(fileResults, format.FileResult{Path: relPath, Entries: entries})
		works = append(works, fileWork{absPath: absPath, content: content, drop: drop})
	}

	if a.fix {
		for _, w := range works {
			if len(w.drop) == 0 {
				continue
			}
			newContent := rewrite.Apply(w.content, w.drop)
			if err := overwrite(w.absPath, newContent); err != nil {
				fmt.Fprintln(stderr, err)
				return exitUsage
			}
		}
		fmt.Fprint(stdout, format.Fix(fileResults))
		return exitOK
	}

	fmt.Fprint(stdout, format.Check(fileResults))
	if pruneCount > 0 {
		return exitPrunesFound
	}
	return exitOK
}
