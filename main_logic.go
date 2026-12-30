package main

import (
	"errors"
	"fmt"
	"io/fs"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/iwamot/gitignore-prune/internal/format"
	"github.com/iwamot/gitignore-prune/internal/parse"
	"github.com/iwamot/gitignore-prune/internal/rewrite"
)

const (
	exitOK          = 0
	exitPrunesFound = 1
	exitUsage       = 2
)

const devVersion = "0.0.0-dev"

type cliArgs struct {
	showHelp    bool
	showVersion bool
	fix         bool
	path        string
}

func parseArgs(argv []string) (cliArgs, error) {
	a := cliArgs{path: "."}
	pathSet := false
	for _, arg := range argv {
		switch arg {
		case "-h", "--help":
			a.showHelp = true
		case "-v", "--version":
			a.showVersion = true
		case "--fix":
			a.fix = true
		default:
			if len(arg) > 0 && arg[0] == '-' {
				return cliArgs{}, fmt.Errorf("unknown flag: %s", arg)
			}
			if pathSet {
				return cliArgs{}, fmt.Errorf("multiple paths given")
			}
			a.path = arg
			pathSet = true
		}
	}
	return a, nil
}

// infoText is what the options that ask about the program itself print, the
// first of them that is given; "" when none is.
func infoText(a cliArgs, version string) string {
	switch {
	case a.showHelp:
		return helpText
	case a.showVersion:
		return version + "\n"
	}
	return ""
}

// resolveVersion picks the most authoritative version string available.
//
// Priority:
//  1. injected (set via `-ldflags '-X main.version=...'` during a GoReleaser
//     build) when it differs from devVersion.
//  2. info.Main.Version when present and not "(devel)" or "" — this is what
//     `go install module@vX.Y.Z` records, even though ldflags don't apply.
//     Its leading "v" is dropped, so every way of installing prints the
//     version as GoReleaser and the Homebrew cask spell it.
//  3. injected (devVersion) as the final fallback.
func resolveVersion(injected string, info *debug.BuildInfo) string {
	if injected != devVersion {
		return injected
	}
	if info != nil {
		v := info.Main.Version
		if v != "" && v != "(devel)" {
			return strings.TrimPrefix(v, "v")
		}
	}
	return injected
}

// inspected is a .gitignore with what git said about each of its entries.
type inspected struct {
	path    string // from the repository root, as it is reported
	absPath string
	content string
	entries []entry
}

// entry is one entry of a .gitignore, and whether it matches nothing.
type entry struct {
	line  parse.Line
	prune bool
}

// replacement is what a file is to hold instead of what it does.
type replacement struct {
	absPath string
	content string
}

// unlessMissing returns err, or nil when it says that there is no such file: a
// .gitignore git lists may be deleted but still tracked, or left out by a
// sparse checkout, and then has no entries to look at.
func unlessMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// readByGit reports whether git takes entries from a .gitignore of this mode,
// which it does from a regular file alone. It does not follow one that is a
// symbolic link, and the file it leads to may belong to something outside the
// repository.
func readByGit(mode fs.FileMode) bool {
	return mode.IsRegular()
}

func hasPrunes(f inspected) bool {
	return slices.ContainsFunc(f.entries, func(e entry) bool { return e.prune })
}

// replacements returns the new content of every file that has an entry to
// prune. The others are left out, so that nothing is written to them.
func replacements(files []inspected) []replacement {
	var out []replacement
	for _, f := range files {
		if !hasPrunes(f) {
			continue
		}
		out = append(out, replacement{absPath: f.absPath, content: rewrite.Apply(f.content, prunedLines(f.entries))})
	}
	return out
}

// prunedLines are the numbers of the lines that hold the entries to prune.
func prunedLines(entries []entry) map[int]bool {
	lines := map[int]bool{}
	for _, e := range entries {
		if e.prune {
			lines[e.line.LineNo] = true
		}
	}
	return lines
}

// report is what is printed about files, once their entries are pruned when
// fix is set.
func report(files []inspected, fix bool) string {
	if fix {
		return format.Fix(results(files))
	}
	return format.Check(results(files))
}

// results is files as the report takes them.
func results(files []inspected) []format.FileResult {
	var out []format.FileResult
	for _, f := range files {
		out = append(out, format.FileResult{Path: f.path, Entries: reported(f.entries)})
	}
	return out
}

// reported is entries as the report takes them.
func reported(entries []entry) []format.Entry {
	var out []format.Entry
	for _, e := range entries {
		status := format.Keep
		if e.prune {
			status = format.Prune
		}
		out = append(out, format.Entry{Status: status, Text: e.line.Text})
	}
	return out
}

// exitCode is what the program ends with after its report. Entries that --fix
// has removed are no longer there to be found.
func exitCode(files []inspected, fix bool) int {
	if !fix && slices.ContainsFunc(files, hasPrunes) {
		return exitPrunesFound
	}
	return exitOK
}
