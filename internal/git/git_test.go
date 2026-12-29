package git

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// TestGitignorePathsAreEachGitignoreOnceInOrder lists every ordered choice of
// four paths, repeats included.
func TestGitignorePathsAreEachGitignoreOnceInOrder(t *testing.T) {
	gitignores := []string{".gitignore", "a b/.gitignore", "a/.gitignore", "\u00e9\n/.gitignore"}
	others := []string{"a.gitignore", ".gitignore.bak", ".gitignore/x", "main.go"}
	all := slices.Concat(gitignores, others)
	for i := range len(all) * len(all) * len(all) * len(all) {
		var listed []string
		listing := ""
		for range 4 {
			listed = append(listed, all[i%len(all)])
			listing += all[i%len(all)] + "\x00"
			i /= len(all)
		}
		var want []string
		for _, p := range gitignores {
			if slices.Contains(listed, p) {
				want = append(want, p)
			}
		}
		if got := gitignorePaths(listing); !slices.Equal(got, want) {
			t.Fatalf("gitignorePaths(%q) = %q; want %q", strings.Split(listing, "\x00"), got, want)
		}
	}
	if got := gitignorePaths(""); len(got) != 0 {
		t.Errorf("gitignorePaths of an empty listing = %q", got)
	}
}

// TestFailedGivesTheWordsOfGit takes what git prints for a directory it cannot
// use, and falls back on the error itself when git said nothing or never ran.
func TestFailedGivesTheWordsOfGit(t *testing.T) {
	for _, command := range []string{"git ls-files", "git rev-parse --show-toplevel"} {
		for _, said := range []string{
			"fatal: not a git repository (or any of the parent directories): .git",
			"fatal: detected dubious ownership in repository at '/r'\nTo add an exception for this directory, call:\n\n\tgit config --global --add safe.directory /r",
			"fatal: this operation must be run in a work tree",
			"warning: a\nfatal: index file corrupt",
		} {
			exit := &exec.ExitError{Stderr: []byte(said + "\n")}
			for _, err := range []error{exit, fmt.Errorf("wrapped: %w", exit)} {
				if got, want := failed(command, err).Error(), command+": "+said; got != want {
					t.Errorf("failed(%q, %v) = %q, want %q", command, err, got, want)
				}
			}
		}
		missing := &exec.Error{Name: "git", Err: exec.ErrNotFound}
		for _, err := range []error{missing, errors.New("signal: killed")} {
			if got := failed(command, err); got.Error() != command+": "+err.Error() || !errors.Is(got, err) {
				t.Errorf("failed(%q, %v) = %q", command, err, got)
			}
		}
	}
}
