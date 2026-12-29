// Package git wraps the git CLI calls used by gitignore-prune. The package
// is the I/O boundary; matching is delegated to git so that interpretation
// of .gitignore patterns is identical to git's own behavior.
package git

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/iwamot/gitignore-prune/internal/pattern"
)

// failed words why command failed. When git ran and said why, its own words
// are the error: they tell a directory outside any repository from one that
// belongs to another user, and carry git's advice on what to do about it.
func failed(command string, err error) error {
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		if said := strings.TrimSpace(string(ee.Stderr)); said != "" {
			return fmt.Errorf("%s: %s", command, said)
		}
	}
	return fmt.Errorf("%s: %w", command, err)
}

// RepoRoot returns the absolute path of the working tree root containing path.
func RepoRoot(path string) (string, error) {
	out, err := exec.Command("git", "-C", path, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", failed("git rev-parse --show-toplevel", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// ListGitignores returns repo-root-relative paths, in path order, of every
// tracked or untracked file whose basename is ".gitignore". Untracked ones
// are included because a .gitignore copied from a template is usually
// still unstaged the first time the tool runs. --exclude-standard keeps the
// untracked walk out of ignored directories, so a vendored
// node_modules/foo/.gitignore is not reported. Submodule and nested
// repository .gitignores are excluded automatically: their files live in
// the inner index, and the untracked walk lists an inner repository as a
// single directory without entering it. The listing is read NUL-separated
// because the line-based form quotes paths with non-ASCII or special bytes.
// A tracked one that is missing from the working tree is still listed.
func ListGitignores(repoRoot string) ([]string, error) {
	out, err := exec.Command("git", "-C", repoRoot, "ls-files", "-z", "-c", "-o", "--exclude-standard").Output()
	if err != nil {
		return nil, failed("git ls-files", err)
	}
	return gitignorePaths(string(out)), nil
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

// ShouldPrune reports whether entryText, an entry of the .gitignore at
// gitignorePath (relative to repoRoot, as returned by ListGitignores), fails
// to match any path in the working tree. The pattern is fed to git via a
// one-line --exclude-from temp file. A single ignored listing combines tracked
// (-c) and untracked (-o) paths; a hit in either marks the entry as matching,
// so it stays. A negated entry is matched by the paths it takes back (see
// pattern.Named).
//
// Git lists files, so a directory it cannot open looks like an empty one, and
// only a warning tells them apart. An entry that matches nothing is then asked
// about again by directory, and stays if it names one git could not open.
//
// --exclude-from knows nothing about where the .gitignore lives, so its
// scope is restored in two parts: git runs in the .gitignore's directory so
// that only paths below it are listed, and the pattern is reanchored to the
// repository root (see pattern.Reanchor) because git resolves --exclude-from
// patterns from there rather than from the current directory.
func ShouldPrune(repoRoot, gitignorePath, entryText string) (bool, error) {
	dir := path.Dir(gitignorePath)
	probe := pattern.Reanchor(dir, pattern.Named(entryText))

	tmp, err := os.CreateTemp("", "gitignore-prune-*.txt")
	if err != nil {
		return false, fmt.Errorf("create temp: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(probe + "\n"); err != nil {
		tmp.Close()
		return false, fmt.Errorf("write temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return false, fmt.Errorf("close temp: %w", err)
	}

	in := filepath.Join(repoRoot, filepath.FromSlash(dir))
	listed, warnings, err := listIgnored(in, tmp.Name(), "-c", "-o")
	if err != nil {
		return false, failed("git ls-files -c -o", err)
	}
	if listed != "" {
		return false, nil
	}
	closed := unopened(warnings)
	if len(closed) == 0 {
		return true, nil
	}
	listed, _, err = listIgnored(in, tmp.Name(), "-o", "--directory", "--full-name")
	if err != nil {
		return false, failed("git ls-files -o --directory", err)
	}
	return !holdsAny(listed, closed), nil
}

// listIgnored lists, NUL-separated, what the patterns in the file excludeFrom
// match in and below dir, along with what git printed on stderr. Git
// translates its warnings, so the locale is set to the one unopened reads.
func listIgnored(dir, excludeFrom string, options ...string) (listed, warnings string, err error) {
	args := append([]string{"-C", dir, "ls-files", "-z", "-i", "--exclude-from=" + excludeFrom}, options...)
	cmd := exec.Command("git", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		// Output leaves this empty when stderr is collected elsewhere.
		ee.Stderr = stderr.Bytes()
	}
	return string(out), stderr.String(), err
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

// holdsAny reports whether a directory in the NUL-separated listing is one of
// dirs or has one of them below it. Directories end with a slash in both.
func holdsAny(listing string, dirs []string) bool {
	for listed := range strings.SplitSeq(listing, "\x00") {
		if strings.HasSuffix(listed, "/") && slices.ContainsFunc(dirs, func(d string) bool { return strings.HasPrefix(d, listed) }) {
			return true
		}
	}
	return false
}
