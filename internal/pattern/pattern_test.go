package pattern

import (
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/gitignore-prune/internal/testutil"
)

// ignored returns the paths of candidates that git ignores in repo, with
// excludes as the file of patterns git resolves from the repository root.
func ignored(t *testing.T, repo, excludes string, candidates []string) []string {
	t.Helper()
	cmd := exec.Command("git", "-C", repo, "-c", "core.excludesFile="+excludes, "check-ignore", "--no-index", "-z", "--stdin")
	cmd.Stdin = strings.NewReader(strings.Join(candidates, "\x00") + "\x00")
	out, err := cmd.Output()
	if err != nil {
		// Exit 1 says that no path is ignored.
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			t.Fatalf("git check-ignore: %v", err)
		}
	}
	return strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })
}

// Git names the same paths for a pattern in the .gitignore of a directory as
// it does, under that directory, for the reanchored pattern read from the
// repository root.
func TestReanchorPreservesGitMatching(t *testing.T) {
	repo := testutil.SetupRepo(t)
	excludes := filepath.Join(t.TempDir(), "excludes")
	files := []string{"foo", "app.log", "bar/baz", "build/root", "tree/root", "a b/c", "#literal", "!literal", "build/ "}
	// Directory names that Git would read as glob syntax, a comment or a
	// negation if the directory were written into a pattern as it is.
	nested := []string{"sub", "a/b", "[ab]", `a\b`, "a?c", "s*", "#x", "!x"}
	for _, dir := range nested {
		for _, name := range []string{"deep/foo", "deep/app.log", "bar/baz", "deep/build/item", "tree/child", "a b/c", "deep/cache/item", "build/ "} {
			files = append(files, dir+"/"+name)
		}
	}
	patterns := []string{
		"foo", "/foo", "bar/baz", "/bar/baz", "*.log", "cache/", "/tree/", "/tree", "**/foo", "**/baz", "tree/**",
		"sub", "a", "b/", "\\#x", "[!]x", "s?*", "*", "**", "/", "//", "  ", "cache/  ", "build/\\ ", "build/\\", "a b/c", "\\#literal", "\\!literal", "missing",
	}
	matched := 0
	for _, dir := range append([]string{".", "empty"}, nested...) {
		var under []string
		for _, name := range append(files, path.Join(dir, ".gitignore")) {
			if dir == "." || strings.HasPrefix(name, dir+"/") {
				under = append(under, name)
			}
		}
		ignore := filepath.Join(repo, filepath.FromSlash(dir), ".gitignore")
		for _, p := range patterns {
			testutil.WriteFile(t, ignore, p+"\n")
			want := ignored(t, repo, os.DevNull, under)
			if err := os.Remove(ignore); err != nil {
				t.Fatal(err)
			}

			reanchored := Reanchor(dir, p)
			testutil.WriteFile(t, excludes, reanchored+"\n")
			if got := ignored(t, repo, excludes, under); !slices.Equal(got, want) {
				t.Errorf("Reanchor(%q, %q) = %q, which names %q, want %q", dir, p, reanchored, got, want)
			}
			matched += len(want)
		}
	}
	if matched == 0 {
		t.Fatal("no pattern matched a path")
	}
}

// An entry with a "!" takes back the paths that the pattern after it names:
// those stop being ignored where everything is, and no others.
func TestNamedIsWhatAnEntryIgnoresOrTakesBack(t *testing.T) {
	repo := testutil.SetupRepo(t)
	excludes := filepath.Join(t.TempDir(), "excludes")
	files := []string{"a", "#a", "!a", "!!a", "!#a", "#", "!", `\a`, "a b"}
	matched := 0
	for _, head := range []string{"", "#", "!", "!!", "!#", `\#`, `\!`, "/", "/#", "/!"} {
		for _, body := range []string{"", "a", "a ", "*", "missing", "[!b]"} {
			p := head + body
			if strings.TrimSpace(p) == "" {
				continue
			}
			testutil.WriteFile(t, excludes, "*\n!"+p+"\n")
			still := ignored(t, repo, excludes, files)
			testutil.WriteFile(t, excludes, Named("!"+p)+"\n")
			named := ignored(t, repo, excludes, files)
			for _, f := range files {
				if slices.Contains(still, f) == slices.Contains(named, f) {
					t.Errorf("Named(%q) = %q, which names %q; the entry leaves %q ignored", "!"+p, Named("!"+p), named, still)
				}
			}
			matched += len(named)
			// Without the "!" an entry is the pattern itself.
			if !strings.HasPrefix(p, "!") && Named(p) != p {
				t.Errorf("Named(%q) = %q, want it as it is", p, Named(p))
			}
		}
	}
	if matched == 0 {
		t.Fatal("no entry named a path")
	}
}

// patternTexts are every text of up to five of the characters that matter to
// where a pattern is anchored and what git trims from it.
func patternTexts() []string {
	out := []string{""}
	frontier := out
	for range 5 {
		var next []string
		for _, s := range frontier {
			for _, c := range []string{"a", "/", " ", `\`} {
				next = append(next, s+c)
			}
		}
		out = append(out, next...)
		frontier = next
	}
	return out
}

// Only spaces at the end go, all of them but one that an odd number of
// backslashes protects.
func TestTrimTrailingSpacesKeepsAProtectedSpace(t *testing.T) {
	for _, p := range patternTexts() {
		want := strings.TrimRight(p, " ")
		backslashes := len(want) - len(strings.TrimRight(want, `\`))
		if want != p && backslashes%2 == 1 {
			want += " "
		}
		if got := trimTrailingSpaces(p); got != want {
			t.Errorf("trimTrailingSpaces(%q) = %q, want %q", p, got, want)
		}
	}
}

// A separator anchors a pattern when something other than spaces git trims
// comes after it, or when it is not the only one at the end.
func TestAnchoredNeedsASeparatorBeforeTheEnd(t *testing.T) {
	for _, head := range []string{"a", "*.log", `\#a`, "a b", `a\ `} {
		for _, spaces := range []string{"", " ", "   "} {
			for p, want := range map[string]bool{
				head: false, head + "/": false, "/" + head: true, "/" + head + "/": true,
				head + "/b": true, head + "/b/": true, "**/" + head: true, head + "//": true, head + `/\ `: true,
			} {
				if got := anchored(p + spaces); got != want {
					t.Errorf("anchored(%q) = %v, want %v", p+spaces, got, want)
				}
			}
		}
	}
}
