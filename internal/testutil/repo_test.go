package testutil

import (
	"slices"
	"testing"
)

// environEntries are entries of an environment with the name of the git
// variable each one is, if any.
var environEntries = []struct{ entry, name string }{
	{"GIT_INDEX_FILE=/repo/.git/index", "GIT_INDEX_FILE"},
	{"GIT_DIR=", "GIT_DIR"},
	{"GIT_CONFIG_PARAMETERS='a=b'", "GIT_CONFIG_PARAMETERS"},
	{"PATH=/usr/bin", ""},
	{"LEGIT_VAR=1", ""},
	{"MY_GIT_DIR=GIT_DIR=/elsewhere", ""},
	{"git_dir=/lower", ""},
	{"GIT_MALFORMED", ""},
	{"=GIT_X=1", ""},
}

// Every environment of up to three entries gives the names of its git
// variables, in order.
func TestGitEnvNamesPicksTheGitVariables(t *testing.T) {
	var walk func(environ, want []string)
	walk = func(environ, want []string) {
		if got := gitEnvNames(environ); !slices.Equal(got, want) {
			t.Errorf("gitEnvNames(%q) = %q, want %q", environ, got, want)
		}
		if len(environ) == 3 {
			return
		}
		for _, e := range environEntries {
			names := slices.Clone(want)
			if e.name != "" {
				names = append(names, e.name)
			}
			walk(append(slices.Clone(environ), e.entry), names)
		}
	}
	walk(nil, nil)
}
