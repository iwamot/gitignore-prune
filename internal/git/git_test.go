package git

import (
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
