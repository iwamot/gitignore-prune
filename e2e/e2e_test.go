// Package e2e exercises the compiled gitignore-prune binary as a subprocess.
// The tests build the actual artifact and verify exit codes, stdout/stderr
// routing, and on-disk effects through a real os.Exec boundary.
package e2e

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iwamot/gitignore-prune/internal/testutil"
)

var binPath string

func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "gitignore-prune-e2e-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, "TestMain: mkdir:", err)
		os.Exit(2)
	}
	binPath = filepath.Join(tmp, "gitignore-prune")
	out, buildErr := exec.Command("go", "build", "-o", binPath, "..").CombinedOutput()
	if buildErr != nil {
		fmt.Fprintf(os.Stderr, "TestMain: go build failed: %v\n%s", buildErr, out)
		os.RemoveAll(tmp)
		os.Exit(2)
	}
	code := m.Run()
	os.RemoveAll(tmp)
	os.Exit(code)
}

type result struct {
	stdout   string
	stderr   string
	exitCode int
}

// runIn runs the binary in dir.
func runIn(t *testing.T, dir string, args ...string) result {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	cmd.Dir = dir
	var so, se bytes.Buffer
	cmd.Stdout = &so
	cmd.Stderr = &se
	if err := cmd.Run(); err != nil {
		if _, ok := errors.AsType[*exec.ExitError](err); !ok {
			t.Fatalf("run %v: %v", args, err)
		}
	}
	return result{stdout: so.String(), stderr: se.String(), exitCode: cmd.ProcessState.ExitCode()}
}

func TestE2E_helpAndVersion(t *testing.T) {
	if r := runIn(t, ".", "--help"); r.exitCode != 0 || !strings.Contains(r.stdout, "Usage:") || r.stderr != "" {
		t.Errorf("--help: %+v", r)
	}
	if r := runIn(t, ".", "--version"); r.exitCode != 0 || strings.TrimSpace(r.stdout) == "" || r.stderr != "" {
		t.Errorf("--version: %+v", r)
	}
}

// A repository with a committed .gitignore and one just copied into a
// subdirectory is checked, pruned and checked again.
func TestE2E_checkThenFix(t *testing.T) {
	repo := testutil.SetupRepo(t)
	root, sub := filepath.Join(repo, ".gitignore"), filepath.Join(repo, "sub", ".gitignore")
	testutil.WriteFile(t, root, "# comment\n*.log\n\nbogus/\nkeep-me/\n")
	testutil.WriteFile(t, filepath.Join(repo, "app.log"), "")
	testutil.WriteFile(t, filepath.Join(repo, "keep-me", "x"), "")
	testutil.RunGit(t, repo, "add", ".gitignore")
	testutil.RunGit(t, repo, "commit", "-q", "-m", "init")
	testutil.WriteFile(t, sub, "/out\r\n!*.tmp\r\n")
	testutil.WriteFile(t, filepath.Join(repo, "sub", "out"), "")

	const body = `=== .gitignore (3 entries) ===
[KEEP]  *.log
[PRUNE] bogus/
[KEEP]  keep-me/

=== sub/.gitignore (2 entries) ===
[KEEP]  /out
[PRUNE] !*.tmp

`
	want := result{stdout: body + "Run with --fix to prune entries marked [PRUNE].\n", exitCode: 1}
	if got := runIn(t, repo); got != want {
		t.Errorf("check in the repository = %+v, want %+v", got, want)
	}
	want = result{stdout: body + "Pruned 2 entries.\n"}
	if got := runIn(t, ".", "--fix", repo); got != want {
		t.Errorf("--fix = %+v, want %+v", got, want)
	}
	for file, want := range map[string]string{root: "# comment\n*.log\n\nkeep-me/\n", sub: "/out\r\n"} {
		if got, err := os.ReadFile(file); err != nil || string(got) != want {
			t.Errorf("%s holds %q, %v; want %q", file, got, err, want)
		}
	}
	if got := runIn(t, ".", repo); got.exitCode != 0 || !strings.HasSuffix(got.stdout, "No prunable entries found.\n") {
		t.Errorf("check after --fix = %+v", got)
	}
}
