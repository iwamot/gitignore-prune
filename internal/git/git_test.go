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

// closedDirs are paths git may name in a warning, as it prints them: from the
// repository root and with a slash at the end.
var closedDirs = []string{"data/", "top/pg/", "it's: x/", "a': b/", "\u65e5\u672c/", "a b/"}

// TestUnopenedReadsOnlyTheWarningsAboutDirectories puts every two directories
// among other lines git prints on stderr, in every order.
func TestUnopenedReadsOnlyTheWarningsAboutDirectories(t *testing.T) {
	others := []string{
		"",
		"warning: unable to access 'data/.gitignore': Permission denied\n",
		"warning: could not open 'data/': Permission denied\n",
		"error: could not open directory 'data/': Permission denied\n",
		"12:00:00.000000 git.c:460 trace: built-in: git ls-files\n",
	}
	for _, reason := range []string{"Permission denied", "Input/output error"} {
		warning := func(dir string) string {
			return "warning: could not open directory '" + dir + "': " + reason + "\n"
		}
		for _, other := range others {
			if got := unopened(other + other); len(got) != 0 {
				t.Errorf("unopened(%q) = %q, want none", other+other, got)
			}
			for _, a := range closedDirs {
				for _, b := range closedDirs {
					for _, lines := range [][]string{
						{other, warning(a), warning(b)}, {warning(a), other, warning(b)}, {warning(a), warning(b), other},
					} {
						stderr := strings.Join(lines, "")
						if got, want := unopened(stderr), []string{a, b}; !slices.Equal(got, want) {
							t.Errorf("unopened(%q) = %q, want %q", stderr, got, want)
						}
					}
				}
			}
		}
	}
}

// TestHoldsAnyFindsADirectoryAtOrAboveOne asks about every listing of two
// paths. A directory holds itself and what is below it, and neither a file nor
// a directory whose name only starts the same holds anything.
func TestHoldsAnyFindsADirectoryAtOrAboveOne(t *testing.T) {
	holds := map[string][]string{
		"data/":      {"data/", "data/pg/", "data/a/b/"},
		"data/pg/":   {"data/pg/"},
		"data/a/":    {"data/a/b/"},
		"data":       nil,
		"dat":        nil,
		"dat/":       nil,
		"pg/":        nil,
		"data/p":     nil,
		"data/pg/x/": nil,
		"empty/":     nil,
	}
	dirs := []string{"data/", "data/pg/", "data/a/b/", "database/"}
	for a := range holds {
		for b := range holds {
			for _, listing := range []string{a + "\x00", a + "\x00" + b + "\x00"} {
				for _, d := range dirs {
					want := slices.Contains(holds[a], d) || strings.Contains(listing, "\x00"+b) && slices.Contains(holds[b], d)
					if got := holdsAny(listing, []string{"other/", d}); got != want {
						t.Errorf("holdsAny(%q, %q) = %v, want %v", listing, d, got, want)
					}
				}
			}
		}
		if holdsAny(a+"\x00", nil) || holdsAny("", []string{a}) {
			t.Errorf("holdsAny with nothing on one side of %q = true", a)
		}
	}
}
