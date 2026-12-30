package git

import (
	"errors"
	"os/exec"
	"slices"
	"testing"
)

var (
	errExit    = &exec.ExitError{}
	errMissing = &exec.Error{Name: "git", Err: exec.ErrNotFound}
)

func TestFailed(t *testing.T) {
	for _, tt := range []struct {
		command, stderr string
		err             error
		want            string
	}{
		{
			"git rev-parse --show-toplevel",
			"fatal: not a git repository (or any of the parent directories): .git\n",
			errExit,
			"git rev-parse --show-toplevel: fatal: not a git repository (or any of the parent directories): .git",
		},
		{
			"git rev-parse --show-toplevel",
			"fatal: detected dubious ownership in repository at '/r'\nTo add an exception for this directory, call:\n\n\tgit config --global --add safe.directory /r\n",
			errExit,
			"git rev-parse --show-toplevel: fatal: detected dubious ownership in repository at '/r'\nTo add an exception for this directory, call:\n\n\tgit config --global --add safe.directory /r",
		},
		{"git ls-files", "fatal: 100%s\n", errExit, "git ls-files: fatal: 100%s"},
		// It said nothing, or never ran.
		{"git ls-files", "", errMissing, `git ls-files: exec: "git": executable file not found in $PATH`},
		{"git ls-files", " \r\n", errors.New("signal: killed"), "git ls-files: signal: killed"},
	} {
		if got := failed(tt.command, tt.stderr, tt.err); got.Error() != tt.want {
			t.Errorf("failed(%q, %q, %v) = %q, want %q", tt.command, tt.stderr, tt.err, got, tt.want)
		}
	}
}

func TestRootPath(t *testing.T) {
	for _, tt := range []struct{ printed, want string }{
		{"/r\n", "/r"},
		{"/\n", "/"},
		{"C:/r\n", "C:/r"},
		{" /日本 \n", " /日本 "},
		{"/a\t\r\n", "/a\t\r"},
		// Only the newline that git adds goes.
		{"/a\n\n", "/a\n"},
		{"", ""},
	} {
		if got := rootPath(tt.printed); got != tt.want {
			t.Errorf("rootPath(%q) = %q, want %q", tt.printed, got, tt.want)
		}
	}
}

func TestGitignorePaths(t *testing.T) {
	for _, tt := range []struct {
		listing string
		want    []string
	}{
		{"", nil},
		{"main.go\x00a.gitignore\x00.gitignore.bak\x00.gitignore/x\x00a/\x00", nil},
		{"b/.gitignore\x00a b/.gitignore\x00main.go\x00.gitignore\x00", []string{".gitignore", "a b/.gitignore", "b/.gitignore"}},
		// A conflict lists one path once for every side.
		{"a/.gitignore\x00a/.gitignore\x00.gitignore\x00a/.gitignore\x00", []string{".gitignore", "a/.gitignore"}},
		{"é\n/.gitignore\x00", []string{"é\n/.gitignore"}},
	} {
		if got := gitignorePaths(tt.listing); !slices.Equal(got, tt.want) {
			t.Errorf("gitignorePaths(%q) = %q, want %q", tt.listing, got, tt.want)
		}
	}
}

func TestProbeFor(t *testing.T) {
	for _, tt := range []struct {
		root, gitignore, entry string
		want                   probe
	}{
		{"/r", ".gitignore", "a", probe{"/r", "a\r\n"}},
		{"/r", ".gitignore", "/a", probe{"/r", "/a\r\n"}},
		{"/r", "d/.gitignore", "a", probe{"/r/d", "/d/**/a\r\n"}},
		{"/r", "d/.gitignore", "/a", probe{"/r/d", "/d/a\r\n"}},
		{"/r", "é d/[z]/.gitignore", "sub/", probe{"/r/é d/[z]", "/é d/\\[z]/**/sub/\r\n"}},
		// A negated entry is asked about by what it takes back.
		{"/r", ".gitignore", "!a", probe{"/r", "a\r\n"}},
		{"/r", "d/.gitignore", "!#a", probe{"/r/d", "/d/**/\\#a\r\n"}},
		// The entry's own carriage return is not the one that git takes off.
		{"/r", ".gitignore", "a\r", probe{"/r", "a\r\r\n"}},
		{"/r", ".gitignore", "a ", probe{"/r", "a \r\n"}},
	} {
		if got := probeFor(tt.root, tt.gitignore, tt.entry); got != tt.want {
			t.Errorf("probeFor(%q, %q, %q) = %+v, want %+v", tt.root, tt.gitignore, tt.entry, got, tt.want)
		}
	}
}

func TestIgnoredArgs(t *testing.T) {
	for _, tt := range []struct {
		dir, excludeFrom string
		options, want    []string
	}{
		{"/r", "/t/patterns", []string{"-c", "-o"}, []string{"-C", "/r", "ls-files", "-z", "-i", "--exclude-from=/t/patterns", "-c", "-o"}},
		{"-d e", "/t/=a b", nil, []string{"-C", "-d e", "ls-files", "-z", "-i", "--exclude-from=/t/=a b"}},
	} {
		if got := ignoredArgs(tt.dir, tt.excludeFrom, tt.options); !slices.Equal(got, tt.want) {
			t.Errorf("ignoredArgs(%q, %q, %q) = %q, want %q", tt.dir, tt.excludeFrom, tt.options, got, tt.want)
		}
	}
}

// Of two values for one name the later one counts.
func TestUntranslated(t *testing.T) {
	for _, tt := range []struct{ environ, want []string }{
		{nil, []string{"LC_ALL=C"}},
		{[]string{"A=1", "LANG=ja_JP.UTF-8"}, []string{"A=1", "LANG=ja_JP.UTF-8", "LC_ALL=C"}},
		{[]string{"LC_ALL=ja_JP.UTF-8", "B="}, []string{"LC_ALL=ja_JP.UTF-8", "B=", "LC_ALL=C"}},
	} {
		if got := untranslated(tt.environ); !slices.Equal(got, tt.want) {
			t.Errorf("untranslated(%q) = %q, want %q", tt.environ, got, tt.want)
		}
	}
}

func TestUnopened(t *testing.T) {
	for _, tt := range []struct {
		warnings string
		want     []string
	}{
		{"", nil},
		{"warning: could not open directory 'data/': Permission denied\n", []string{"data/"}},
		{
			"warning: could not open directory 'top/pg/': Input/output error\n" +
				"12:00:00.000000 git.c:460 trace: built-in: git ls-files\n" +
				"warning: could not open directory 'a b/': Permission denied\n",
			[]string{"top/pg/", "a b/"},
		},
		// The path may hold what ends it.
		{"warning: could not open directory 'it's: x/': Permission denied\n", []string{"it's: x/"}},
		{"warning: could not open directory 'a': b/': Permission denied\n", []string{"a': b/"}},
		// Not about a directory, no warning, or cut short.
		{"warning: unable to access 'data/.gitignore': Permission denied\n", nil},
		{"warning: could not open 'data/': Permission denied\n", nil},
		{"error: could not open directory 'data/': Permission denied\n", nil},
		{"warning: could not open directory 'data/", nil},
	} {
		if got := unopened(tt.warnings); !slices.Equal(got, tt.want) {
			t.Errorf("unopened(%q) = %q, want %q", tt.warnings, got, tt.want)
		}
	}
}

func TestJudge(t *testing.T) {
	for _, tt := range []struct {
		listed, warnings string
		prune            bool
		closed           []string
	}{
		{"a\x00", "", false, nil},
		{"a\x00b/c\x00", "warning: could not open directory 'data/': Permission denied\n", false, nil},
		{"", "", true, nil},
		{"", "warning: unable to access 'x': Permission denied\n", true, nil},
		{"", "warning: could not open directory 'data/': Permission denied\n", false, []string{"data/"}},
	} {
		if prune, closed := judge(tt.listed, tt.warnings); prune != tt.prune || !slices.Equal(closed, tt.closed) {
			t.Errorf("judge(%q, %q) = %v, %q; want %v, %q", tt.listed, tt.warnings, prune, closed, tt.prune, tt.closed)
		}
	}
}

func TestHoldsNone(t *testing.T) {
	for _, tt := range []struct {
		listing string
		dirs    []string
		want    bool
	}{
		{"", []string{"data/"}, true},
		{"data/\x00", nil, true},
		// The directory itself, or one above it.
		{"data/\x00", []string{"data/"}, false},
		{"data/\x00", []string{"other/", "data/a/b/"}, false},
		{"x\x00data/a/\x00", []string{"data/a/b/"}, false},
		// One below it, beside it, or of a name that only starts the same.
		{"data/pg/\x00", []string{"data/"}, true},
		{"empty/\x00", []string{"data/"}, true},
		{"dat/\x00", []string{"data/"}, true},
		{"data/\x00", []string{"database/"}, true},
		{"pg/\x00", []string{"data/pg/"}, true},
		// A file holds nothing.
		{"data\x00dat\x00", []string{"data/"}, true},
	} {
		if got := holdsNone(tt.listing, tt.dirs); got != tt.want {
			t.Errorf("holdsNone(%q, %q) = %v, want %v", tt.listing, tt.dirs, got, tt.want)
		}
	}
}
