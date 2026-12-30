package main

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"reflect"
	"runtime/debug"
	"slices"
	"syscall"
	"testing"

	"github.com/iwamot/gitignore-prune/internal/format"
	"github.com/iwamot/gitignore-prune/internal/parse"
)

func TestParseArgs(t *testing.T) {
	for _, tt := range []struct {
		argv []string
		want cliArgs
	}{
		{nil, cliArgs{path: "."}},
		{[]string{"-h"}, cliArgs{showHelp: true, path: "."}},
		{[]string{"--help"}, cliArgs{showHelp: true, path: "."}},
		{[]string{"-v"}, cliArgs{showVersion: true, path: "."}},
		{[]string{"--version"}, cliArgs{showVersion: true, path: "."}},
		{[]string{"--fix"}, cliArgs{fix: true, path: "."}},
		{[]string{"some/dir"}, cliArgs{path: "some/dir"}},
		{[]string{"fix"}, cliArgs{path: "fix"}},
		{[]string{""}, cliArgs{path: ""}},
		{[]string{"--fix", "some/dir"}, cliArgs{fix: true, path: "some/dir"}},
		{[]string{"some/dir", "--fix"}, cliArgs{fix: true, path: "some/dir"}},
		{[]string{"--fix", "--fix"}, cliArgs{fix: true, path: "."}},
		{[]string{"-v", "d", "-h", "--fix"}, cliArgs{showHelp: true, showVersion: true, fix: true, path: "d"}},
	} {
		if got, err := parseArgs(tt.argv); err != nil || got != tt.want {
			t.Errorf("parseArgs(%q) = %+v, %v; want %+v", tt.argv, got, err, tt.want)
		}
	}
}

func TestParseArgsRefuses(t *testing.T) {
	for _, tt := range []struct {
		argv []string
		want string
	}{
		{[]string{"--unknown"}, "unknown flag: --unknown"},
		{[]string{"--fix=1"}, "unknown flag: --fix=1"},
		{[]string{"-"}, "unknown flag: -"},
		{[]string{"--"}, "unknown flag: --"},
		{[]string{"-hv"}, "unknown flag: -hv"},
		{[]string{"-h", "d", "-x"}, "unknown flag: -x"},
		{[]string{"a", "b"}, "multiple paths given"},
		{[]string{".", "."}, "multiple paths given"},
		{[]string{"", ""}, "multiple paths given"},
		// The first that cannot be read is the one named.
		{[]string{"a", "b", "-x"}, "multiple paths given"},
		{[]string{"-x", "-y"}, "unknown flag: -x"},
	} {
		if got, err := parseArgs(tt.argv); got != (cliArgs{}) || err == nil || err.Error() != tt.want {
			t.Errorf("parseArgs(%q) = %+v, %v; want %q", tt.argv, got, err, tt.want)
		}
	}
}

func TestInfoText(t *testing.T) {
	for _, tt := range []struct {
		args    cliArgs
		version string
		want    string
	}{
		{cliArgs{}, "1.2.3", ""},
		{cliArgs{fix: true, path: "x"}, "1.2.3", ""},
		{cliArgs{showHelp: true}, "1.2.3", helpText},
		{cliArgs{showVersion: true}, "1.2.3", "1.2.3\n"},
		{cliArgs{showVersion: true}, "", "\n"},
		{cliArgs{showHelp: true, showVersion: true, fix: true, path: "x"}, "1.2.3", helpText},
		{cliArgs{showVersion: true, fix: true, path: "x"}, "1.2.3", "1.2.3\n"},
	} {
		if got := infoText(tt.args, tt.version); got != tt.want {
			t.Errorf("infoText(%+v, %q) = %q, want %q", tt.args, tt.version, got, tt.want)
		}
	}
}

func TestResolveVersion(t *testing.T) {
	for _, tt := range []struct {
		injected string
		info     *debug.BuildInfo
		want     string
	}{
		// What GoReleaser put in comes first.
		{"1.2.3", nil, "1.2.3"},
		{"1.2.3", &debug.BuildInfo{Main: debug.Module{Version: "v4.5.6"}}, "1.2.3"},
		{"", nil, ""},
		// What go install recorded, in the same spelling.
		{devVersion, &debug.BuildInfo{Main: debug.Module{Version: "v4.5.6"}}, "4.5.6"},
		{devVersion, &debug.BuildInfo{Main: debug.Module{Version: "4.5.6"}}, "4.5.6"},
		{devVersion, &debug.BuildInfo{Main: debug.Module{Version: "v4.5.6-preview.v2+build.v3"}}, "4.5.6-preview.v2+build.v3"},
		{devVersion, &debug.BuildInfo{Main: debug.Module{Version: "v0.0.0-20260102030405-abcdef123456"}}, "0.0.0-20260102030405-abcdef123456"},
		// go build and go run record none.
		{devVersion, nil, "0.0.0-dev"},
		{devVersion, &debug.BuildInfo{}, "0.0.0-dev"},
		{devVersion, &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, "0.0.0-dev"},
	} {
		if got := resolveVersion(tt.injected, tt.info); got != tt.want {
			t.Errorf("resolveVersion(%q, %+v) = %q, want %q", tt.injected, tt.info, got, tt.want)
		}
	}
}

var (
	errDenied = &fs.PathError{Op: "lstat", Path: "/r/.gitignore", Err: syscall.EACCES}
	errOther  = errors.New("no such file or directory")
)

func TestUnlessMissing(t *testing.T) {
	for _, tt := range []struct{ err, want error }{
		{nil, nil},
		{fs.ErrNotExist, nil},
		{syscall.ENOENT, nil},
		{&fs.PathError{Op: "lstat", Path: "/r/.gitignore", Err: syscall.ENOENT}, nil},
		{fmt.Errorf("read: %w", fs.ErrNotExist), nil},
		{fs.ErrPermission, fs.ErrPermission},
		{errDenied, errDenied},
		// A directory on the way that is a file now.
		{syscall.ENOTDIR, syscall.ENOTDIR},
		{syscall.EIO, syscall.EIO},
		{errOther, errOther},
	} {
		if got := unlessMissing(tt.err); got != tt.want {
			t.Errorf("unlessMissing(%v) = %v, want %v", tt.err, got, tt.want)
		}
	}
}

func TestReadByGit(t *testing.T) {
	for _, tt := range []struct {
		mode fs.FileMode
		want bool
	}{
		{0, true},
		{0o644, true},
		{0o777 | fs.ModeSetuid, true},
		{0o755 | fs.ModeDir, false},
		{0o644 | fs.ModeNamedPipe, false},
		{fs.ModeSymlink, false},
		{0o777 | fs.ModeSymlink, false},
	} {
		if got := readByGit(tt.mode); got != tt.want {
			t.Errorf("readByGit(%v) = %v, want %v", tt.mode, got, tt.want)
		}
	}
}

// Files as they are once git was asked about them.
var (
	keepsAll = inspected{
		path: "a/.gitignore", absPath: "/r/a/.gitignore", content: "*.log\n",
		entries: []entry{{line: parse.Line{LineNo: 1, Kind: parse.KindEntry, Text: "*.log"}}},
	}
	prunesOne = inspected{
		path: "b/.gitignore", absPath: "/r/b/.gitignore", content: "# c\r\nold/\r\n*.tmp",
		entries: []entry{
			{line: parse.Line{LineNo: 2, Kind: parse.KindEntry, Text: "old/"}, prune: true},
			{line: parse.Line{LineNo: 3, Kind: parse.KindEntry, Text: "*.tmp"}},
		},
	}
	prunesAll = inspected{
		path: "c/.gitignore", absPath: "/r/c/.gitignore", content: "x\n\ny\n",
		entries: []entry{
			{line: parse.Line{LineNo: 1, Kind: parse.KindEntry, Text: "x"}, prune: true},
			{line: parse.Line{LineNo: 3, Kind: parse.KindEntry, Text: "y"}, prune: true},
		},
	}
	noEntries = inspected{path: "d/.gitignore", absPath: "/r/d/.gitignore", content: "# none\n"}
)

func TestHasPrunes(t *testing.T) {
	for _, tt := range []struct {
		file inspected
		want bool
	}{
		{keepsAll, false},
		{prunesOne, true},
		{prunesAll, true},
		{noEntries, false},
		{inspected{}, false},
	} {
		if got := hasPrunes(tt.file); got != tt.want {
			t.Errorf("hasPrunes(%+v) = %v, want %v", tt.file, got, tt.want)
		}
	}
}

func TestReplacements(t *testing.T) {
	for _, tt := range []struct {
		files []inspected
		want  []replacement
	}{
		{nil, nil},
		{[]inspected{keepsAll, noEntries}, nil},
		{
			[]inspected{keepsAll, prunesOne, noEntries, prunesAll},
			[]replacement{{absPath: "/r/b/.gitignore", content: "# c\r\n*.tmp"}, {absPath: "/r/c/.gitignore", content: "\n"}},
		},
	} {
		if got := replacements(tt.files); !slices.Equal(got, tt.want) {
			t.Errorf("replacements(%+v) = %+v, want %+v", tt.files, got, tt.want)
		}
	}
}

func TestPrunedLines(t *testing.T) {
	for _, tt := range []struct {
		entries []entry
		want    map[int]bool
	}{
		{nil, map[int]bool{}},
		{keepsAll.entries, map[int]bool{}},
		{prunesOne.entries, map[int]bool{2: true}},
		{prunesAll.entries, map[int]bool{1: true, 3: true}},
	} {
		if got := prunedLines(tt.entries); !maps.Equal(got, tt.want) {
			t.Errorf("prunedLines(%+v) = %v, want %v", tt.entries, got, tt.want)
		}
	}
}

func TestReport(t *testing.T) {
	for _, tt := range []struct {
		files []inspected
		fix   bool
		want  string
	}{
		{nil, false, "No prunable entries found.\n"},
		{nil, true, "No prunable entries found.\n"},
		{
			[]inspected{keepsAll, prunesOne},
			false,
			"=== a/.gitignore (1 entry) ===\n[KEEP]  *.log\n\n" +
				"=== b/.gitignore (2 entries) ===\n[PRUNE] old/\n[KEEP]  *.tmp\n\n" +
				"Run with --fix to prune entries marked [PRUNE].\n",
		},
		{
			[]inspected{keepsAll, prunesOne},
			true,
			"=== a/.gitignore (1 entry) ===\n[KEEP]  *.log\n\n" +
				"=== b/.gitignore (2 entries) ===\n[PRUNE] old/\n[KEEP]  *.tmp\n\n" +
				"Pruned 1 entry.\n",
		},
	} {
		if got := report(tt.files, tt.fix); got != tt.want {
			t.Errorf("report(%+v, %v) = %q, want %q", tt.files, tt.fix, got, tt.want)
		}
	}
}

func TestResults(t *testing.T) {
	for _, tt := range []struct {
		files []inspected
		want  []format.FileResult
	}{
		{nil, nil},
		{
			[]inspected{prunesOne, noEntries},
			[]format.FileResult{
				{Path: "b/.gitignore", Entries: []format.Entry{{Status: format.Prune, Text: "old/"}, {Status: format.Keep, Text: "*.tmp"}}},
				{Path: "d/.gitignore"},
			},
		},
	} {
		if got := results(tt.files); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("results(%+v) = %+v, want %+v", tt.files, got, tt.want)
		}
	}
}

func TestReported(t *testing.T) {
	for _, tt := range []struct {
		entries []entry
		want    []format.Entry
	}{
		{nil, nil},
		{prunesOne.entries, []format.Entry{{Status: format.Prune, Text: "old/"}, {Status: format.Keep, Text: "*.tmp"}}},
	} {
		if got := reported(tt.entries); !slices.Equal(got, tt.want) {
			t.Errorf("reported(%+v) = %+v, want %+v", tt.entries, got, tt.want)
		}
	}
}

func TestExitCode(t *testing.T) {
	for _, tt := range []struct {
		files []inspected
		fix   bool
		want  int
	}{
		{nil, false, 0},
		{nil, true, 0},
		{[]inspected{keepsAll, noEntries}, false, 0},
		{[]inspected{keepsAll, prunesOne}, false, 1},
		{[]inspected{prunesAll, keepsAll}, false, 1},
		// They are gone by then.
		{[]inspected{keepsAll, prunesOne}, true, 0},
	} {
		if got := exitCode(tt.files, tt.fix); got != tt.want {
			t.Errorf("exitCode(%+v, %v) = %d, want %d", tt.files, tt.fix, got, tt.want)
		}
	}
}
