package git

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/iwamot/gitignore-prune/internal/pattern"
)

// failed words why command failed. When git said why on stderr, its own words
// are the error: they tell a directory outside any repository from one that
// belongs to another user, and carry git's advice on what to do about it.
func failed(command, stderr string, err error) error {
	if said := strings.TrimSpace(stderr); said != "" {
		return fmt.Errorf("%s: %s", command, said)
	}
	return fmt.Errorf("%s: %w", command, err)
}

// rootPath reads what git rev-parse --show-toplevel prints: the path and a
// newline. The path itself may end with a space.
func rootPath(printed string) string {
	return strings.TrimSuffix(printed, "\n")
}

// gitignorePaths picks the .gitignores out of a NUL-separated listing, each
// once and in path order. git prints untracked paths before tracked ones, and
// a path in a merge conflict once for every side of it.
func gitignorePaths(listing string) []string {
	var paths []string
	for p := range strings.SplitSeq(listing, "\x00") {
		if path.Base(p) == ".gitignore" {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths)
}

// probe is how git is asked about one entry: in what directory, and with what
// in the file of patterns.
type probe struct {
	dir      string
	patterns string
}

// probeFor asks about entryText, an entry of the .gitignore at gitignorePath,
// which is relative to repoRoot.
//
// --exclude-from knows nothing about where the .gitignore lives, so its
// scope is restored in two parts: git runs in the .gitignore's directory so
// that only paths below it are listed, and the pattern is reanchored to the
// repository root (see pattern.Reanchor) because git resolves --exclude-from
// patterns from there rather than from the current directory. A negated entry
// is matched by the paths it takes back (see pattern.Named).
//
// git takes one carriage return off the end of a line. The one written here
// is for that, so that one belonging to the entry stays part of it.
func probeFor(repoRoot, gitignorePath, entryText string) probe {
	dir := path.Dir(gitignorePath)
	return probe{
		dir:      filepath.Join(repoRoot, filepath.FromSlash(dir)),
		patterns: pattern.Reanchor(dir, pattern.Named(entryText)) + "\r\n",
	}
}

// ignoredArgs are the arguments that make git list, NUL-separated, what the
// patterns in the file excludeFrom match in and below dir.
func ignoredArgs(dir, excludeFrom string, options []string) []string {
	return append([]string{"-C", dir, "ls-files", "-z", "-i", "--exclude-from=" + excludeFrom}, options...)
}

// untranslated is environ with the locale in which git does not translate its
// warnings, which is the one unopened reads.
func untranslated(environ []string) []string {
	return append(slices.Clone(environ), "LC_ALL=C")
}

// unopened returns the directories that git, by its untranslated warnings,
// could not open, each relative to the repository root and with a slash at
// the end. Every other line is left alone.
func unopened(warnings string) []string {
	var dirs []string
	for line := range strings.Lines(warnings) {
		rest, ok := strings.CutPrefix(line, "warning: could not open directory '")
		if !ok {
			continue
		}
		// The path may hold a quote; the reason after it does not.
		if end := strings.LastIndex(rest, "': "); end >= 0 {
			dirs = append(dirs, rest[:end])
		}
	}
	return dirs
}

// judge reports whether an entry can go, told by what git listed for it and
// what it warned of. One that matched a path stays. One that matched none can
// go only when git saw every directory: otherwise closed is those it could not
// open, which are still to be asked about.
func judge(listed, warnings string) (prune bool, closed []string) {
	if listed != "" {
		return false, nil
	}
	closed = unopened(warnings)
	return closed == nil, closed
}

// holdsNone reports whether no directory in the NUL-separated listing is one of
// dirs or has one of them below it. Directories end with a slash in both.
func holdsNone(listing string, dirs []string) bool {
	for listed := range strings.SplitSeq(listing, "\x00") {
		if strings.HasSuffix(listed, "/") && slices.ContainsFunc(dirs, func(d string) bool { return strings.HasPrefix(d, listed) }) {
			return false
		}
	}
	return true
}
