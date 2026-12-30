package testutil

import (
	"slices"
	"testing"
)

func TestGitEnvNames(t *testing.T) {
	for _, tt := range []struct{ environ, want []string }{
		{nil, nil},
		{[]string{"PATH=/usr/bin", "LEGIT_VAR=1", "git_dir=/lower"}, nil},
		{
			[]string{"GIT_INDEX_FILE=/r/.git/index", "PATH=/usr/bin", "GIT_DIR=", "GIT_CONFIG_PARAMETERS='a=b'"},
			[]string{"GIT_INDEX_FILE", "GIT_DIR", "GIT_CONFIG_PARAMETERS"},
		},
		{[]string{"MY_GIT_DIR=GIT_DIR=/elsewhere", "GIT_NO_VALUE", "=GIT_X=1", ""}, nil},
	} {
		if got := gitEnvNames(tt.environ); !slices.Equal(got, tt.want) {
			t.Errorf("gitEnvNames(%q) = %q, want %q", tt.environ, got, tt.want)
		}
	}
}
