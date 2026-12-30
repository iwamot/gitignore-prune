// Package git wraps the git CLI calls used by gitignore-prune. The package
// is the I/O boundary; matching is delegated to git so that interpretation
// of .gitignore patterns is identical to git's own behavior.
package git

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// run runs git in the environment env, or in this program's own when env is
// nil, and returns what it printed.
func run(env []string, args ...string) (stdout, stderr string, err error) {
	var out, errOut bytes.Buffer
	cmd := exec.Command("git", args...)
	cmd.Env = env
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

// RepoRoot returns the absolute path of the working tree root containing path.
func RepoRoot(path string) (string, error) {
	stdout, stderr, err := run(nil, "-C", path, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", failed("git rev-parse --show-toplevel", stderr, err)
	}
	return rootPath(stdout), nil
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
	stdout, stderr, err := run(nil, "-C", repoRoot, "ls-files", "-z", "-c", "-o", "--exclude-standard")
	if err != nil {
		return nil, failed("git ls-files", stderr, err)
	}
	return gitignorePaths(stdout), nil
}

// ShouldPrune reports whether entryText, an entry of the .gitignore at
// gitignorePath (relative to repoRoot, as returned by ListGitignores), fails
// to match any path in the working tree. The pattern is fed to git via a
// one-line --exclude-from temp file (see probeFor). A single ignored listing
// combines tracked (-c) and untracked (-o) paths; a hit in either marks the
// entry as matching, so it stays.
func ShouldPrune(repoRoot, gitignorePath, entryText string) (bool, error) {
	p := probeFor(repoRoot, gitignorePath, entryText)

	tmp, err := os.MkdirTemp("", "gitignore-prune-*")
	if err != nil {
		return false, fmt.Errorf("create temp: %w", err)
	}
	// A directory that cannot be removed stays behind unreported.
	defer os.RemoveAll(tmp)
	excludeFrom := filepath.Join(tmp, "patterns")
	if err := os.WriteFile(excludeFrom, []byte(p.patterns), 0o600); err != nil {
		return false, fmt.Errorf("write temp: %w", err)
	}
	return namesNothing(p.dir, excludeFrom)
}

// namesNothing reports whether the pattern in the file excludeFrom matches no
// path in and below dir.
//
// Git lists files, so a directory it cannot open looks like an empty one, and
// only a warning tells them apart. A pattern that matches nothing is then asked
// about again by directory, and does match if it names one git could not open.
func namesNothing(dir, excludeFrom string) (bool, error) {
	listed, stderr, err := listIgnored(dir, excludeFrom, "-c", "-o")
	if err != nil {
		return false, failed("git ls-files -c -o", stderr, err)
	}
	prune, closed := judge(listed, stderr)
	if closed == nil {
		return prune, nil
	}
	listed, stderr, err = listIgnored(dir, excludeFrom, "-o", "--directory", "--full-name")
	if err != nil {
		return false, failed("git ls-files -o --directory", stderr, err)
	}
	return holdsNone(listed, closed), nil
}

// listIgnored lists, NUL-separated, what the patterns in the file excludeFrom
// match in and below dir, along with the warnings git printed.
func listIgnored(dir, excludeFrom string, options ...string) (listed, stderr string, err error) {
	return run(untranslated(os.Environ()), ignoredArgs(dir, excludeFrom, options)...)
}
