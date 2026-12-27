package main

import (
	"fmt"
	"math/rand"
	"runtime/debug"
	"testing"
	"testing/quick"
)

// argUnit is one argument with what it asks for, or the error it is.
type argUnit struct {
	arg  string
	set  func(*cliArgs)
	path bool
	err  string
}

var argUnits = []argUnit{
	{arg: "-h", set: func(a *cliArgs) { a.showHelp = true }},
	{arg: "--help", set: func(a *cliArgs) { a.showHelp = true }},
	{arg: "-v", set: func(a *cliArgs) { a.showVersion = true }},
	{arg: "--version", set: func(a *cliArgs) { a.showVersion = true }},
	{arg: "--fix", set: func(a *cliArgs) { a.fix = true }},
	{arg: "some/dir", path: true},
	{arg: "fix", path: true},
	{arg: ".", path: true},
	{arg: "", path: true},
	{arg: "--unknown", err: "unknown flag: --unknown"},
	{arg: "--fix=1", err: "unknown flag: --fix=1"},
	{arg: "-", err: "unknown flag: -"},
}

// Every command line of up to four arguments sets what its arguments ask for,
// in any order, with the current directory as the path when none is given. The
// first argument that cannot be read, or the second path, is the error.
func TestParseArgsReadsWhatTheArgumentsAsk(t *testing.T) {
	var walk func(units []argUnit)
	walk = func(units []argUnit) {
		var argv []string
		want, wantErr, paths := cliArgs{path: "."}, "", 0
		for _, u := range units {
			argv = append(argv, u.arg)
			if u.path {
				paths++
			}
			switch {
			case wantErr != "":
			case u.err != "":
				wantErr = u.err
			case paths > 1:
				wantErr = "multiple paths given"
			case u.path:
				want.path = u.arg
			default:
				u.set(&want)
			}
		}
		if wantErr != "" {
			want = cliArgs{}
		}
		got, err := parseArgs(argv)
		if got != want || (err == nil) != (wantErr == "") || err != nil && err.Error() != wantErr {
			t.Fatalf("parseArgs(%q) = %+v, %v; want %+v, %q", argv, got, err, want, wantErr)
		}
		if len(units) == 4 {
			return
		}
		for _, u := range argUnits {
			walk(append(units[:len(units):len(units)], u))
		}
	}
	walk(nil)
}

func TestResolveVersionHonorsSourcePriority(t *testing.T) {
	property := func(major, minor, patch uint16) bool {
		injected := fmt.Sprintf("%d.%d.%d", major, minor, patch)
		// Interior v characters belong to the version, even when a leading v is removed.
		stable := fmt.Sprintf("%d.%d.%d", patch, major, minor)
		recorded := fmt.Sprintf("%s-preview.v%d+build.v%d", stable, minor, major)
		sources := []struct {
			info *debug.BuildInfo
			want string
		}{
			{nil, devVersion},
			{&debug.BuildInfo{}, devVersion},
			{&debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, devVersion},
			{&debug.BuildInfo{Main: debug.Module{Version: stable}}, stable},
			{&debug.BuildInfo{Main: debug.Module{Version: "v" + stable}}, stable},
			{&debug.BuildInfo{Main: debug.Module{Version: recorded}}, recorded},
			{&debug.BuildInfo{Main: debug.Module{Version: "v" + recorded}}, recorded},
		}
		for _, source := range sources {
			gotInjected := resolveVersion(injected, source.info)
			gotFallback := resolveVersion(devVersion, source.info)
			if gotInjected != injected || gotFallback != source.want {
				t.Logf("info=%+v: injected=%q, want %q; fallback=%q, want %q", source.info, gotInjected, injected, gotFallback, source.want)
				return false
			}
		}
		return true
	}
	if err := quick.Check(property, &quick.Config{MaxCount: 256, Rand: rand.New(rand.NewSource(1))}); err != nil {
		t.Fatal(err)
	}
}
